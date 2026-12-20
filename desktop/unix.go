//go:build linux || darwin

package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
)

//go:embed Synko.html
var page string

func init() { runtime.LockOSThread() }

func configureSpeech(_ *exec.Cmd) {}

func locations() (string, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", "", err
	}
	downloads := filepath.Join(home, "Downloads")
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile(filepath.Join(base, "user-dirs.dirs")); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				if dir, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_DOWNLOAD_DIR="); ok {
					dir = strings.Replace(strings.Trim(dir, "\""), "$HOME", home, 1)
					if filepath.IsAbs(dir) && filepath.Clean(dir) != home {
						downloads = dir
					}
				}
			}
		}
		base = os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(base) {
			base = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(base, "Synko"), filepath.Join(downloads, "Synko"), nil
}
func localKey(root string) ([]byte, error) {
	name := filepath.Join(root, "device.key")
	st, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		for _, n := range []string{"Identity.dat", "Library.dat"} {
			if _, err := os.Stat(filepath.Join(root, n)); !errors.Is(err, os.ErrNotExist) {
				return nil, errors.New("chave local indisponível")
			}
		}
		data := make([]byte, 32)
		rand.Read(data)
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		if _, err = f.Write(data); err == nil {
			err = f.Sync()
		}
		if end := f.Close(); err == nil {
			err = end
		}
		return data, err
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() != 32 || st.Mode()&0077 != 0 {
		return nil, errors.New("permissões da chave inválidas")
	}
	return os.ReadFile(name)
}

type queue struct {
	mu      sync.Mutex
	pending []string
	resync  bool
	notices []nativeNotice
	prefs   *nativeNotice
	raise   bool
	contact string
}

// Native events are never replayed from history or forwarded to WebKit.
// Keep them separate so a transfer progress burst cannot erase a delivery.
type nativeNotice struct {
	K, Title, Body, Contact string
	Test, Alerts, Previews  bool
	Clear                   bool
}

func (q *queue) push(raw string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if strings.Contains(raw, `"k":"arrival"`) || strings.Contains(raw, `"k":"prefs"`) {
		var v nativeNotice
		if json.Unmarshal([]byte(raw), &v) == nil {
			switch v.K {
			case "arrival":
				if v.Body != "" && (q.prefs == nil || q.prefs.Alerts) {
					if len(q.notices) >= 64 {
						// Under a flood keep the most recent banner.
						q.notices = q.notices[:1]
					}
					q.notices = append(q.notices, v)
				}
				return
			case "prefs":
				old := q.prefs
				if old == nil || old.Alerts != v.Alerts || old.Previews != v.Previews {
					v.Clear = !v.Alerts || (old != nil && old.Previews && !v.Previews)
					if v.Clear {
						q.notices = nil
					}
					q.prefs = &v
					q.notices = append(q.notices, v)
				}
			}
		}
	}
	if len(q.pending) > 256 {
		q.pending = nil
		q.resync = true
	}
	q.pending = append(q.pending, raw)
}

func (q *queue) activate(contact string) {
	q.mu.Lock()
	q.raise, q.contact = true, contact
	q.mu.Unlock()
}

// Called only by the GTK / Cocoa timer, including while WebKit is reloading.
func (q *queue) deliverNotices(show func(nativeNotice), focus func()) {
	q.mu.Lock()
	list, raise := q.notices, q.raise
	q.notices, q.raise = nil, false
	q.mu.Unlock()
	for _, n := range list {
		show(n)
	}
	if raise {
		focus()
	}
}

// A single native UI timer drains events on the application thread. No
// JavaScript or widget method is invoked from a Go network goroutine.
func (q *queue) drain(a *app, run func(string)) {
	q.mu.Lock()
	more := q.resync
	q.resync = false
	list := q.pending
	q.pending = nil
	if !more && q.contact != "" {
		cmd, _ := json.Marshal(map[string]string{"k": "notification-open", "contact": q.contact})
		list = append(list, string(cmd))
		q.contact = ""
	}
	q.mu.Unlock()
	if more {
		a.engine.Post("{\"k\":\"sync\"}")
		return
	}
	for _, raw := range list {
		// Pass a quoted string rather than interpolating message content.
		arg, _ := json.Marshal(raw)
		run("window.synkoReceive && window.synkoReceive(JSON.parse(" + string(arg) + "))")
	}
}
func runNative() error {
	root, docs, err := locations()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() || st.Mode()&0022 != 0 {
		return errors.New("a pasta privada do Synko não é segura")
	}
	lock, err := os.OpenFile(filepath.Join(root, "active.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return errors.New("o Synko já está aberto")
	}
	secret, err := localKey(root)
	if err != nil {
		return err
	}
	defer clear(secret)
	q := &queue{}
	a, err := start(root, docs, secret, q.push, true)
	if err != nil {
		return fmt.Errorf("não foi possível abrir as conversas: %w", err)
	}
	defer a.close()
	return window(a, q)
}
