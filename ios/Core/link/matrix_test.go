package link

import (
	"bytes"
	"crypto/rand"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var platforms = []string{"Windows", "Mac", "Linux", "iPhone"}

// All desktop shells and iOS use this engine. Exercise BOTH directions of
// initiation here. Java's Session is covered separately by AndroidProbe.
func TestPlatformMatrix(t *testing.T) {
	for _, first := range platforms {
		for _, second := range platforms {
			t.Run(first+"-to-"+second, func(t *testing.T) {
				a, b := makeNamed(t, first), makeNamed(t, second)
				connectPair(t, a, b, true)
				froms := []*device{a, b}
				for i, d := range froms {
					other := froms[1-i]
					name := d.platform + "-para-" + other.platform + ".bin"
					text := "Olá, " + other.platform + "! ✓"
					d.send(text)
					data := make([]byte, blockSize*2+137)
					rand.Read(data)
					p := filepath.Join(t.TempDir(), name)
					if err := os.WriteFile(p, data, 0600); err != nil {
						t.Fatal(err)
					}
					sid, _, _ := d.snapshot()
					if !d.Import(sid, p, "", false) {
						t.Fatal("failed to import file")
					}
					until(t, "delivery", func() bool {
						return d.has(name, "done", true) && other.has(name, "done", false) && d.has(text, "done", true) && other.has(text, "done", false)
					})
					_, _, list := other.snapshot()
					var found bool
					for _, m := range list {
						if !m.Out && m.Name == name {
							b, err := os.ReadFile(other.Location(m.ID))
							if err != nil || !bytes.Equal(b, data) || digest(b) != m.SHA {
								t.Fatal("wrong file contents", err)
							}
							found = true
						}
					}
					if !found {
						t.Fatal("no received copy")
					}
					in := arrivals(other)
					if len(in) != 2 || in[0]["body"] != "Nova mensagem" || in[1]["body"] != "Arquivo recebido" ||
						in[0]["contact"] != other.Slot || in[1]["contact"] != other.Slot {
						t.Fatalf("unexpected arrival events %v", in)
					}
				}
				a.post(object{"k": "disconnect"})
				until(t, "closed", func() bool { return a.idle() && b.idle() })
				connectPair(t, a, b, false)
				b.send("reconexão")
				until(t, "reconnected", func() bool { return a.has("reconexão", "done", false) })
				a.post(object{"k": "sync"})
				b.post(object{"k": "sync"})
				if len(arrivals(a)) != 3 || len(arrivals(b)) != 2 {
					t.Fatal("lost or repeated arrival after reconnect")
				}
			})
		}
	}
}

func TestSwitchAndRestart(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	root := t.TempDir()
	docs := t.TempDir()
	create := func() *device {
		e, err := NewDevice(root, docs, key, "Mac", nil)
		if err != nil {
			t.Fatal(err)
		}
		return &device{Engine: e}
	}
	a := create()
	b, c := makeNamed(t, "Linux"), makeNamed(t, "iPhone")
	connectPair(t, a, b, true)
	a.send("segredo do Linux")
	p := filepath.Join(t.TempDir(), "anexo.txt")
	if err := os.WriteFile(p, []byte("texto"), 0600); err != nil {
		t.Fatal(err)
	}
	sid, _, _ := a.snapshot()
	if !a.Import(sid, p, "", false) {
		t.Fatal("cannot import")
	}
	until(t, "first message", func() bool { return a.has("segredo do Linux", "done", true) && a.has("anexo.txt", "done", true) })
	_, _, list := a.snapshot()
	file := list[1].ID
	first := a.Slot
	a.post(object{"k": "pref", "key": "alerts", "value": "off"})
	a.post(object{"k": "pref", "key": "previews", "value": "on"})
	a.post(object{"k": "switch", "key": first})
	if a.Slot == first || len(a.Others) != 1 || len(a.Log) != 0 || a.Location(file) != "" || a.Paired.Token != "" {
		t.Fatal("slot isolation")
	}
	second := a.Slot
	until(t, "server released", b.idle)
	connectPair(t, c, a, true)
	c.send("lembrança do iPhone")
	until(t, "second message", func() bool { return a.has("lembrança do iPhone", "done", false) })
	a.post(object{"k": "switch", "key": first, "id": first})
	if a.Slot != second {
		t.Fatal("stale UI selected a different peer")
	}
	a.SetNetwork(false, "")
	until(t, "other disconnected", c.idle)
	a = create()
	if !a.Muted || !a.Previews {
		t.Fatal("device alert settings lost after restart")
	}
	if a.Slot != second || len(a.Others) != 1 || !a.has("lembrança do iPhone", "done", false) || a.has("segredo do Linux", "done", true) {
		t.Fatal("lost history on restart")
	}
	a.post(object{"k": "switch", "id": first, "key": second})
	if !a.Muted || !a.Previews {
		t.Fatal("device alert settings changed with the active contact")
	}
	if a.Slot != first || a.Location(file) == "" || a.has("lembrança do iPhone", "done", false) || !a.has("segredo do Linux", "done", true) {
		t.Fatal("wrong conversation")
	}
	connectPair(t, a, b, false)
	a.post(object{"k": "text", "sid": sid, "text": "stale"})
	a.send("restaurado")
	until(t, "back to first", func() bool { return b.has("restaurado", "done", false) })
	if b.has("stale", "done", false) {
		t.Fatal("stale selection delivered")
	}
	a.SetNetwork(false, "")
	a = create()
	if a.Slot != first || len(a.Others) != 1 || a.Others[0].ID != second {
		t.Fatal("restart after switch")
	}
	for _, n := range []string{"Chat-" + second + ".dat", "Library.dat"} {
		data, err := os.ReadFile(filepath.Join(root, n))
		if err != nil || bytes.Contains(data, []byte("segredo")) || bytes.Contains(data, []byte("lembrança")) || bytes.Contains(data, []byte(a.Paired.Token)) {
			t.Fatal("encrypted archive error", err)
		}
	}
}

func TestNearbyOnlyWhenAvailable(t *testing.T) {
	d := makeNamed(t, "Linux")
	n := netip.MustParsePrefix("192.168.2.32/23")
	local := netip.MustParseAddr("192.168.3.11")
	if broadcast(n).String() != "192.168.3.255" {
		t.Fatal("bad broadcast")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	d.networks = []netip.Prefix{n}
	d.listeners[n.Addr()] = listener
	nonce := random(16)
	q := "SYNKO?1:" + nonce
	response := d.beacon(local, q)
	if !strings.HasPrefix(response, "SYNKO!1:"+nonce+":") || nearbyName(response, nonce) != d.name || nearbyName(response, random(16)) != "" {
		t.Fatal("invalid discovery")
	}
	if d.beacon(netip.MustParseAddr("192.168.4.11"), q) != "" || d.beacon(n.Addr(), q) != "" || d.beacon(local, q+"!") != "" {
		t.Fatal("out-of-range request")
	}
	d.enabled = false
	if d.beacon(local, q) != "" {
		t.Fatal("broadcast while paused")
	}
}
