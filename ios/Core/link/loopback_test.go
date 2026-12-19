package link

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Test-only transport. No exceptions for loopback are built into the app's
// address validation. Only the dial/accept is replaced here.
type device struct {
	*Engine
	logMu  sync.Mutex
	events []string
}

func makeDevice(t *testing.T) *device { return makeNamed(t, "iPhone") }
func makeNamed(t *testing.T, platform string) *device {
	t.Helper()
	d := &device{}
	key := make([]byte, 32)
	rand.Read(key)
	root := t.TempDir()
	e, err := NewDevice(filepath.Join(root, "Private"), filepath.Join(root, "Documents"), key, platform, func(raw string) {
		d.logMu.Lock()
		defer d.logMu.Unlock()
		d.events = append(d.events, raw)
	})
	if err != nil {
		t.Fatal(err)
	}
	d.Engine = e
	e.running = true
	t.Cleanup(func() { d.SetNetwork(false, "") })
	return d
}
func (d *device) snapshot() (string, string, []item) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var sid, code string
	if s := d.active; s != nil {
		if s.online {
			sid = s.token
		}
		code = s.code
	}
	list := make([]item, len(d.Log))
	for i, x := range d.Log {
		list[i] = x.Item
	}
	return sid, code, list
}
func (d *device) event(k string) object {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	for i := len(d.events) - 1; i >= 0; i-- {
		var data object
		if json.Unmarshal([]byte(d.events[i]), &data) == nil && data["k"] == k {
			return data
		}
	}
	return object{}
}
func (d *device) post(o object) {
	b, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	d.Post(string(b))
}
func (d *device) send(text string) {
	sid, _, _ := d.snapshot()
	d.post(object{"k": "text", "sid": sid, "text": text})
}
func (d *device) startLocal(raw net.Conn, client bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.running = true
	d.enabled = true
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{engine: d.Engine, ctx: ctx, cancel: cancel, token: random(16), client: client,
		local: "127.0.0.1", remote: "127.0.0.1", commands: make(chan command, 96), answer: make(chan bool, 1)}
	d.active = s
	d.failure = ""
	go s.run(raw, d.Paired)
}
func (d *device) idle() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.active == nil }
func (d *device) has(name, status string, out bool) bool {
	_, _, list := d.snapshot()
	for _, m := range list {
		if m.Name == name && m.Status == status && m.Out == out {
			return true
		}
	}
	return false
}
func until(t *testing.T, name string, f func() bool) {
	t.Helper()
	end := time.Now().Add(15 * time.Second)
	for time.Now().Before(end) {
		if f() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", name)
}
func begin(t *testing.T, a, b *device) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	inbound, err := net.DialTimeout("tcp4", l.Addr().String(), time.Second*5)
	if err != nil {
		t.Fatal(err)
	}
	outbound, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	a.startLocal(inbound, true)
	b.startLocal(outbound, false)
}
func connectPair(t *testing.T, a, b *device, fresh bool) {
	t.Helper()
	begin(t, a, b)
	if fresh {
		until(t, "matching code", func() bool {
			_, x, _ := a.snapshot()
			_, y, _ := b.snapshot()
			return len(x) == 8 && x == y
		})
		_, code, _ := a.snapshot()
		a.post(object{"k": "approve", "code": code})
		b.post(object{"k": "approve", "code": "invalid"})
		if sid, _, _ := b.snapshot(); sid != "" {
			t.Fatal("approval bypass")
		}
		b.post(object{"k": "approve", "code": code})
	}
	until(t, "online", func() bool {
		x, _, _ := a.snapshot()
		y, _, _ := b.snapshot()
		return x != "" && y != "" && x != y
	})
}
func TestTwoDevices(t *testing.T) {
	a, b := makeDevice(t), makeDevice(t)
	connectPair(t, a, b, true)
	old, _, _ := a.snapshot()
	text := "Olá 👋, <teste> & café\n2ª linha"
	a.send(text)
	b.send("✓")
	until(t, "both texts", func() bool {
		return a.has(text, "done", true) && b.has(text, "done", false) && b.has("✓", "done", true) && a.has("✓", "done", false)
	})
	if a.Paired.Token != b.Paired.Token || a.Paired.Pin != b.pin {
		t.Fatal("pairing mismatch")
	}
	for _, d := range []*device{a, b} {
		d.logMu.Lock()
		for _, ev := range d.events {
			if strings.Contains(ev, d.Paired.Token) || strings.Contains(ev, d.pin) || strings.Contains(ev, d.documents) {
				t.Fatal("private data exposed")
			}
		}
		d.logMu.Unlock()
	}
	data := make([]byte, blockSize*9+257)
	rand.Read(data)
	for _, d := range []*device{a, b} {
		p := filepath.Join(t.TempDir(), "cópia ☀.bin")
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
		sid, _, _ := d.snapshot()
		if !d.Import(sid, p, "", false) {
			t.Fatal("import")
		}
		if !d.Import(sid, p, "", false) {
			t.Fatal("duplicate import")
		}
		if err := os.WriteFile(p, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if !d.Import(sid, p, "vazio.txt", false) {
			t.Fatal("empty file")
		}
	}
	for _, d := range []*device{a, b} {
		until(t, "full duplex files", func() bool {
			_, _, list := d.snapshot()
			count := 0
			for _, m := range list {
				if m.Kind == "file" && m.Status == "done" && m.Loaded == m.Size {
					count++
				}
			}
			return count == 6
		})
		_, _, list := d.snapshot()
		for _, m := range list {
			if m.Kind != "file" {
				continue
			}
			stored, err := os.ReadFile(d.Location(m.ID))
			if err != nil || digest(stored) != m.SHA || m.Size > 0 && !bytes.Equal(stored, data) {
				t.Fatalf("invalid copy %s %v", m.Name, err)
			}
		}
		if _, err := os.Stat(filepath.Join(d.documents, "cópia ☀ (2).bin")); err != nil {
			t.Fatal(err)
		}
	}
	a.SetNetwork(false, "")
	until(t, "close when backgrounded", b.idle)
	connectPair(t, a, b, false)
	a.post(object{"k": "text", "sid": old, "text": "stale"})
	if a.event("toast")["text"] == nil {
		t.Fatal("stale session not rejected")
	}
	a.send("reconectado")
	until(t, "reconnect", func() bool { return b.has("reconectado", "done", false) })
	if b.has("stale", "done", false) {
		t.Fatal("replayed command")
	}
	b.post(object{"k": "erase"})
	_, _, items := b.snapshot()
	if len(items) != 0 || b.Paired.Token == "" {
		t.Fatal("erase")
	}
	if _, err := os.Stat(filepath.Join(b.documents, "cópia ☀.bin")); err != nil {
		t.Fatal("user file deleted")
	}
	b.post(object{"k": "forget"})
	until(t, "forget", a.idle)
	if b.Paired.Token != "" {
		t.Fatal("credential persisted")
	}
}
func TestRejectPinAndBusy(t *testing.T) {
	a, b, c := makeDevice(t), makeDevice(t), makeDevice(t)
	begin(t, a, b)
	until(t, "pair prompt", func() bool { _, code, _ := b.snapshot(); return code != "" })
	_, code, _ := b.snapshot()
	b.post(object{"k": "reject", "code": code})
	until(t, "rejected", a.idle)
	if b.Paired.Token != "" || a.Paired.Token != "" {
		t.Fatal("premature trust")
	}
	connectPair(t, a, b, true)
	a.post(object{"k": "disconnect"})
	until(t, "disconnected", b.idle)
	begin(t, a, c) // different identity
	until(t, "changed pin", func() bool { return a.idle() && c.idle() })
	if a.Paired.Pin != b.pin || c.Paired.Token != "" {
		t.Fatal("untrusted device")
	}
	begin(t, c, b) // occupied server
	until(t, "busy", func() bool { return c.idle() && b.idle() })
	if c.Paired.Token != "" || b.Paired.Token != a.Paired.Token {
		t.Fatal("trust replaced")
	}
}
