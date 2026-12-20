package main

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The microphone lives in a separate, short-lived process. Input to that
// process is a control pipe only. Its output never goes to the link engine.
type speechRequest struct {
	id, sid  string
	cancel   context.CancelFunc
	input    io.WriteCloser
	stopping bool
}
type dictation struct {
	mu      sync.Mutex
	current *speechRequest
	closed  bool
	// Only the Windows host sets these, once on startup.
	binary, modelDir string
}

func speechPaths() (binary, modelDir string) {
	path, err := os.Executable()
	if err != nil {
		return "", ""
	}
	dir := filepath.Dir(path)
	modelDir = dir
	switch runtime.GOOS {
	case "darwin":
		modelDir = filepath.Join(dir, "..", "Resources")
	case "linux":
		if dir == "/usr/bin" {
			dir = "/usr/lib/synko"
			modelDir = "/usr/share/synko"
		}
	}
	if runtime.GOARCH == "amd64" && fastSpeechCPU() {
		if fast := filepath.Join(dir, "SynkoVoiceAvx2"); isExecutable(fast) {
			return fast, modelDir
		}
	}
	return filepath.Join(dir, "SynkoVoice"), modelDir
}
func isExecutable(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0111 != 0
}
func (a *app) suspendInput() {
	a.speech.suspend(false)
	a.emit(map[string]string{"k": "suspend"})
}
func (v *dictation) dropLocked() {
	r := v.current
	if r == nil {
		return
	}
	v.current = nil
	r.cancel()
	if r.input != nil {
		r.input.Close()
	}
}
func (v *dictation) suspend(closing bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if closing {
		v.closed = true
	}
	v.dropLocked()
}
func (v *dictation) keepSession(sid string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.current != nil && v.current.sid != sid {
		v.dropLocked()
	}
}
func (a *app) speechEvent(id, phase, words, reason string) {
	a.emit(map[string]string{"k": "dictation", "id": id, "phase": phase, "text": words, "error": reason})
}
func (a *app) dictate(c command) {
	v := &a.speech
	if c.Type == "suspend" {
		v.suspend(false)
		return
	}
	if len(c.ID) < 1 || len(c.ID) > 48 || strings.IndexFunc(c.ID, func(ch rune) bool {
		return !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'z' || ch == '-')
	}) >= 0 {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return
	}
	valid := a.current(c.Sid)
	switch c.Type {
	case "start":
		if !valid {
			a.speechEvent(c.ID, "cancelled", "", "")
			return
		}
		if v.current != nil {
			a.speechEvent(c.ID, "failed", "", "busy")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Second)
		r := &speechRequest{id: c.ID, sid: c.Sid, cancel: cancel}
		v.current = r
		go a.runSpeech(ctx, r)
	case "stop", "cancel":
		r := v.current
		if r == nil || r.id != c.ID {
			return
		}
		if c.Type == "cancel" || !valid || r.sid != c.Sid {
			v.dropLocked()
			return
		}
		if !r.stopping {
			r.stopping = true
			if r.input != nil {
				_, _ = io.WriteString(r.input, "s")
			}
		}
	}
}
func (a *app) runSpeech(ctx context.Context, r *speechRequest) {
	v := &a.speech
	defer r.cancel()
	notify := func(phase, text, reason string, final bool) {
		v.mu.Lock()
		if v.current != r {
			v.mu.Unlock()
			return
		}
		if final {
			v.current = nil
		}
		v.mu.Unlock()
		if a.current(r.sid) {
			a.speechEvent(r.id, phase, text, reason)
		}
	}
	binary, dir := v.binary, v.modelDir
	if binary == "" {
		binary, dir = speechPaths()
	}
	if !filepath.IsAbs(binary) || !filepath.IsAbs(dir) {
		notify("failed", "", "model", true)
		return
	}
	if st, err := os.Stat(filepath.Join(dir, "ggml-base-q5_1.bin")); err != nil || !st.Mode().IsRegular() || st.Size() != 59707625 {
		notify("failed", "", "model", true)
		return
	}
	cmd := exec.CommandContext(ctx, binary, "--capture")
	cmd.Dir = dir
	configureSpeech(cmd)
	input, err := cmd.StdinPipe()
	if err != nil {
		notify("failed", "", "model", true)
		return
	}
	defer input.Close()
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		notify("failed", "", "model", true)
		return
	}
	v.mu.Lock()
	if v.current == r {
		r.input = input
		if r.stopping {
			_, _ = io.WriteString(input, "s")
		}
	} else {
		r.cancel()
	}
	v.mu.Unlock()
	lines := bufio.NewScanner(out)
	words, reason := "", "model"
	for lines.Scan() {
		s := lines.Text()
		switch {
		case s == "live" || s == "working":
			notify(s, "", "", false)
		case strings.HasPrefix(s, "text:") && len(s) <= 20005 && utf8.ValidString(s):
			words = strings.TrimSpace(s[5:])
		case s == "failed:microphone", s == "failed:empty", s == "failed:model", s == "failed:limit":
			reason = s[7:]
		}
	}
	if lines.Err() != nil {
		r.cancel()
	}
	if err := cmd.Wait(); err == nil && words != "" && ctx.Err() == nil {
		notify("text", words, "", true)
	} else {
		if ctx.Err() != nil {
			reason = "timeout"
		}
		notify("failed", "", reason, true)
	}
}
