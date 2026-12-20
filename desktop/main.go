// Synko's desktop front ends are local, single-window applications. No HTTP
// server, web account or cloud service is needed for the interface or files.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"synko.local/iphone/link"
)

const version = "0.7.0"

var platform = map[string]string{"darwin": "Mac", "linux": "Linux", "windows": "Windows"}[runtime.GOOS]

type app struct {
	engine      *link.Engine
	docs, vault string
	cancel      context.CancelFunc
	notify      func(string)
	busy        chan struct{}
	inbox       chan func()
	done        chan struct{}
	view        sync.Mutex
	sid         string
	speech      dictation
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version":
			fmt.Printf("Synko %s %s %s\n", version, platform, runtime.GOARCH)
			return
		case "--autoteste", "--self-test":
			if err := link.SelfTest(platform); err != nil {
				fmt.Fprintln(os.Stderr, "Synko:", err)
				os.Exit(1)
			}
			fmt.Printf("Synko %s %s %s OK: TLS, texto, arquivo, ZIP, reconexao e SHA-256\n", version, platform, runtime.GOARCH)
			return
		}
	}
	if err := runNative(); err != nil {
		fmt.Fprintln(os.Stderr, "Synko:", err)
		os.Exit(1)
	}
}
func networks() string {
	var out []string
	adapters, _ := net.Interfaces()
	for _, a := range adapters {
		if a.Flags&net.FlagUp == 0 || a.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		name := strings.ToLower(a.Name)
		if strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "virbr") ||
			strings.HasPrefix(name, "vboxnet") || strings.HasPrefix(name, "utun") || strings.HasPrefix(name, "br-") {
			continue
		}
		addresses, _ := a.Addrs()
		for _, item := range addresses {
			n, err := netip.ParsePrefix(item.String())
			if err != nil || !n.Addr().Is4() || !n.Addr().IsPrivate() && !n.Addr().IsLinkLocalUnicast() || n.Bits() < 1 || n.Bits() > 30 {
				continue
			}
			out = append(out, n.String())
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		order := func(x string) int {
			switch {
			case strings.HasPrefix(x, "192.168."):
				return 0
			case strings.HasPrefix(x, "10."):
				return 1
			case strings.HasPrefix(x, "169.254."):
				return 3
			}
			return 2
		}
		return order(out[i]) < order(out[j])
	})
	return strings.Join(out, " ")
}
func start(root, docs string, secret []byte, emit func(string), live bool) (*app, error) {
	ctx, cancel := context.WithCancel(context.Background())
	a := &app{cancel: cancel, docs: docs, vault: root, notify: emit, busy: make(chan struct{}, 1), inbox: make(chan func(), 64), done: make(chan struct{})}
	e, err := link.NewDevice(root, docs, secret, platform, func(s string) {
		if strings.Contains(s, "\"k\":\"state\"") {
			var v struct{ K, Sid string }
			if json.Unmarshal([]byte(s), &v) == nil && v.K == "state" {
				a.view.Lock()
				a.sid = v.Sid
				a.view.Unlock()
				a.speech.keepSession(v.Sid)
			}
		}
		emit(s)
	})
	if err != nil {
		cancel()
		return nil, err
	}
	a.engine = e
	if live {
		e.SetNetwork(true, networks())
		go e.Advertise(ctx)
	} else {
		e.SetNetwork(true, "")
	}
	go func() {
		defer close(a.done)
		tick := time.NewTicker(3 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if live {
					e.SetNetwork(true, networks())
				}
			}
		}
	}()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case fn := <-a.inbox:
				if ctx.Err() == nil {
					fn()
				}
			}
		}
	}()
	return a, nil
}
func (a *app) close() {
	a.speech.suspend(true)
	a.cancel()
	<-a.done
	a.engine.SetNetwork(false, "")
}
func (a *app) emit(v any) {
	b, err := json.Marshal(v)
	if err == nil {
		a.notify(string(b))
	}
}
func (a *app) toast(s string) { a.emit(map[string]any{"k": "toast", "text": s}) }
func (a *app) current(sid string) bool {
	a.view.Lock()
	defer a.view.Unlock()
	return sid != "" && a.sid == sid
}
func (a *app) choose(sid string, paths []string, dir bool) {
	if len(paths) == 0 {
		return
	}
	if len(paths) > 40 {
		a.toast("Escolha até 40 itens por vez.")
		return
	}
	if !a.current(sid) {
		a.toast("A conversa mudou. Selecione os itens novamente.")
		return
	}
	select {
	case a.inbox <- func() {
		if dir {
			a.toast("Preparando a pasta em ZIP…")
		}
		for _, path := range paths {
			if !a.current(sid) {
				return
			}
			if !validSelection(path) || overlapsPrivate(path, a.vault) {
				a.toast("Escolha uma pasta ou um arquivo fora dos dados privados do Synko.")
				continue
			}
			if !a.engine.Import(sid, path, "", dir) {
				a.toast("Não consegui preparar o item. Confira o acesso e o espaço disponível.")
			}
		}
	}:
	default:
		a.toast("Aguarde a preparação dos outros arquivos.")
	}
}

// Never package the current transfer, the local identity or another
// conversation, even if a parent directory was selected as a folder.
func overlapsPrivate(path, root string) bool {
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(root), "Universal") {
		root = filepath.Dir(root) // includes the previous Local and iPhone profiles
	}
	source, err := filepath.EvalSymlinks(path)
	if err != nil {
		return true
	}
	private, err := filepath.EvalSymlinks(root)
	if err != nil {
		return true
	}
	contains := func(parent, child string) bool {
		st, err := os.Stat(parent)
		if err != nil {
			return true
		}
		for {
			cur, err := os.Stat(child)
			if err != nil {
				return true
			}
			if os.SameFile(st, cur) {
				return true
			}
			up := filepath.Dir(child)
			if child == up {
				return false
			}
			child = up
		}
	}
	return contains(source, private) || contains(private, source)
}

func validSelection(path string) bool {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, "\\\\") || strings.ContainsRune(path, 0) || filepath.Dir(path) == path {
		return false
	}
	clean := filepath.Clean(path)
	if runtime.GOOS != "windows" {
		for _, p := range []string{"/dev", "/proc", "/sys"} {
			if clean == p || strings.HasPrefix(clean, p+"/") {
				return false
			}
		}
	}
	return true
}

type command struct {
	K, Sid, ID, Type, Key, Value, Text, URL string
	Large                                   bool
}

func webLink(raw string) bool {
	if len(raw) > 8192 || strings.ContainsAny(raw, "\\ \t\n\r") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Opaque == ""
}

// Only the native chooser may call choose(). There is deliberately no
// import-by-path command accessible to the page.
func (a *app) command(raw string) {
	if len(raw) > 2801000 {
		return
	}
	var c command
	if json.Unmarshal([]byte(raw), &c) != nil || len(c.K) > 24 || len(raw) > 36000 && c.K != "capture" {
		return
	}
	switch c.K {
	case "dictate":
		a.dictate(c)
	case "copy":
		if len(c.ID) != 32 || len(c.Text) == 0 || len(c.Text) > 20000 || strings.IndexByte(c.Text, 0) >= 0 {
			return
		}
		if copyText(c.Text) {
			a.emit(map[string]any{"k": "copied", "id": c.ID})
		} else {
			a.toast("Não consegui copiar esta mensagem.")
		}
	case "open-link":
		if webLink(c.URL) {
			openLink(a, c.URL)
		}
	case "pick":
		if a.current(c.Sid) {
			pick(a, c)
		}
	case "view", "downloads":
		file := ""
		if c.K == "view" {
			file = a.engine.Location(c.ID)
			if file == "" {
				a.toast("O arquivo já foi movido ou está indisponível.")
				return
			}
		}
		reveal(a, file)
	case "image":
		go func() {
			a.busy <- struct{}{}
			defer func() { <-a.busy }()
			file := a.engine.Location(c.ID)
			if file == "" {
				return
			}
			size := 420
			if c.Large {
				size = 1440
			}
			encoded := thumbnail(file, size)
			if encoded != "" && a.engine.Location(c.ID) == file {
				a.emit(map[string]any{"k": "image", "data": encoded, "large": c.Large, "id": c.ID})
			}
		}()
	case "capture":
		if c.Type == "photo" {
			a.engine.Post(raw)
		}
	case "sync", "notification-test", "wake", "scan", "connect", "approve", "reject", "pref", "disconnect", "forget", "erase", "switch", "voice", "sample", "text", "pause", "resume", "cancel":
		a.engine.Post(raw)
	}
}
func thumbnail(path string, cap int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > 80<<20 {
		return ""
	}
	cfg, _, err := image.DecodeConfig(io.LimitReader(f, 4<<20))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 65535 || cfg.Height > 65535 || cfg.Width*cfg.Height > 36_000_000 {
		return ""
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return ""
	}
	img, _, err := image.Decode(io.LimitReader(f, 80<<20))
	if err != nil {
		return ""
	}
	w, h := cfg.Width, cfg.Height
	if m := max(w, h); m > cap {
		w = max(1, w*cap/m)
		h = max(1, h*cap/m)
	}
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			small.Set(x, y, img.At(x*cfg.Width/w, y*cfg.Height/h))
		}
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, small, &jpeg.Options{Quality: 83}) != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}
