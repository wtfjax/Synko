package link

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func arrivals(d *device) []object {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	var all []object
	for _, event := range d.events {
		var v object
		if json.Unmarshal([]byte(event), &v) == nil && v["k"] == "arrival" {
			all = append(all, v)
		}
	}
	return all
}

func TestArrivalPolicy(t *testing.T) {
	d := makeDevice(t)
	d.mu.Lock()
	d.Paired.Name = "Meu PC"
	id := random(16)
	for _, m := range []item{
		{ID: id, Kind: "file", Status: "running"},
		{ID: id, Kind: "file", Status: "paused"},
		{ID: id, Kind: "file", Status: "failed"},
		{ID: random(16), Kind: "file", Status: "cancelled"},
		{ID: random(16), Kind: "file", Status: "done", Saved: "../pessoal"},
		{ID: random(16), Kind: "file", Status: "done"},
		{ID: random(16), Kind: "text", Out: true, Status: "done"},
	} {
		d.record(entry{Item: m})
	}
	d.sync()
	d.mu.Unlock()
	if len(arrivals(d)) != 0 {
		t.Fatal("unexpected notice for old or unfinished item")
	}
	d.post(object{"k": "pref", "key": "previews", "value": "on"})
	d.mu.Lock()
	file := item{ID: random(16), Kind: "file", Name: "foto.jpg", Status: "running"}
	d.record(entry{Item: file})
	file.Status = "done"
	file.Saved = "foto (2).jpg"
	d.record(entry{Item: file})
	d.record(entry{Item: file})
	d.sync()
	d.mu.Unlock()
	a := arrivals(d)
	if len(a) != 1 || a[0]["body"] != "Arquivo recebido · foto (2).jpg" || a[0]["title"] != "Meu PC" {
		t.Fatalf("%v", a)
	}
	d.post(object{"k": "notification-test", "title": "Ignore", "body": "Ignore"})
	a = arrivals(d)
	if len(a) != 2 || a[1]["test"] != true || a[1]["title"] != "Synko" || a[1]["body"] == "Ignore" {
		t.Fatal(a)
	}
	d.post(object{"k": "pref", "key": "alerts", "value": "off"})
	d.post(object{"k": "notification-test"})
	d.post(object{"k": "sync"})
	if len(arrivals(d)) != 2 || d.event("prefs")["alerts"] != false {
		t.Fatal("muted alerts replayed")
	}
	if v := noticeText("\tOi \r\n  \u202ecom\u0000 áudio 👋", 100); v != "Oi com áudio 👋" {
		t.Fatal(v)
	}
	if v := noticeText(strings.Repeat("🎧", 100), 167); units(v) > 168 || !strings.HasSuffix(v, "…") {
		t.Fatal(v)
	}
}

func TestLiveArrivalBothWays(t *testing.T) {
	a, b := makeNamed(t, "Windows"), makeNamed(t, "iPhone")
	connectPair(t, a, b, true)
	b.post(object{"k": "pref", "key": "previews", "value": "on"})
	a.send("Olá 👋\nsem internet")
	b.send("privado")
	until(t, "text", func() bool { return a.has("privado", "done", false) && b.has("Olá 👋\nsem internet", "done", false) })
	p := filepath.Join(t.TempDir(), "imagem.jpg")
	if err := os.WriteFile(p, []byte("teste"), 0600); err != nil {
		t.Fatal(err)
	}
	sid, _, _ := a.snapshot()
	if !a.Import(sid, p, "", false) {
		t.Fatal("import")
	}
	until(t, "file", func() bool { return b.has("imagem.jpg", "done", false) && a.has("imagem.jpg", "done", true) })
	a.post(object{"k": "sync"})
	b.post(object{"k": "sync"})
	x, y := arrivals(a), arrivals(b)
	if len(x) != 1 || len(y) != 2 || x[0]["body"] != "Nova mensagem" || y[0]["body"] != "Olá 👋 sem internet" || y[1]["body"] != "Arquivo recebido · imagem.jpg" || y[1]["contact"] != b.Slot {
		t.Fatalf("%v / %v", x, y)
	}
	b.post(object{"k": "pref", "key": "alerts", "value": "off"})
	a.send("silencioso")
	until(t, "muted message", func() bool { return b.has("silencioso", "done", false) })
	b.post(object{"k": "pref", "key": "alerts", "value": "on"})
	b.post(object{"k": "sync"})
	if len(arrivals(b)) != 2 {
		t.Fatal("muted or replayed delivery")
	}
}
