package link

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWireLimits(t *testing.T) {
	id := random(16)
	block := bytes.Repeat([]byte{42}, blockSize)
	p, err := readFrame(bytes.NewReader(frame(id, block)))
	if err != nil || !bytes.Equal(p.data, block) || p.ID != id {
		t.Fatal("data framing")
	}
	for _, n := range []int32{0, 1, -blockSize - 1, maxPacket + 1, -2147483648} {
		if _, err = readFrame(bytes.NewReader(binary.BigEndian.AppendUint32(nil, uint32(n)))); !errors.Is(err, badPacket) {
			t.Fatal(n, err)
		}
	}
	for _, b := range [][]byte{frame(strings.Repeat("z", 32), []byte{1}), frame(id, block)[:49], {0, 0, 0, 2, '{', '}'}, {0, 0, 0, 2, 255, 255}} {
		if _, err = readFrame(bytes.NewReader(b)); err == nil {
			t.Fatal("malformed input")
		}
	}
	if _, err = encode(object{"k": "long", "a": strings.Repeat("b", maxPacket)}); err == nil {
		t.Fatal("oversized record")
	}
	if units("👋x") != 3 || valid("Á", 2) || !valid("ab1f", 4) {
		t.Fatal("UTF16/hex")
	}
	n := netip.MustParsePrefix("192.168.49.21/24")
	for _, ip := range []string{"192.168.49.0", "192.168.49.255", "192.168.49.21", "192.168.4.1", "10.20.3.2", "127.0.0.1", "1.1.1.1", "::1", "fe80::1", "224.0.0.1"} {
		if matches(n, netip.MustParseAddr(ip)) {
			t.Fatal(ip)
		}
	}
	if !matches(n, netip.MustParseAddr("192.168.49.1")) {
		t.Fatal("group owner unreachable")
	}
}

func TestFilesPrivateAndPortable(t *testing.T) {
	d := makeDevice(t)
	for _, s := range []string{"../../moved", "..", "/etc/file", "c:\\share\\p", "nul.txt", "COM1", "lpt² .bat", " \u202exxx", "a\u0000b", strings.Repeat("📁", 200) + ".png"} {
		leaf := clean(s)
		if !safeLeaf(leaf) || reserved.MatchString(leaf) || len(leaf) > 195 || units(leaf) > 155 || strings.Contains(leaf, "\u202e") {
			t.Fatal(leaf)
		}
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Empty"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "Férias"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{".private", filepath.Join("Férias", "foto.jpg")} {
		if err := os.WriteFile(filepath.Join(root, key), []byte("synko"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	os.Symlink(d.root, filepath.Join(root, "externo"))
	archive, err := os.CreateTemp(t.TempDir(), "*.zip")
	if err != nil {
		t.Fatal(err)
	}
	if err = folder(context.Background(), root, archive); err != nil {
		t.Fatal(err)
	}
	archive.Close()
	zr, err := zip.OpenReader(archive.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) != 3 {
		t.Fatal("unexpected archive contents", zr.File)
	}
	file, err := zr.Open("Férias/foto.jpg")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(got) != "synko" {
		t.Fatal("ZIP content")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	interrupted, err := os.CreateTemp(t.TempDir(), "*.zip")
	if err != nil {
		t.Fatal(err)
	}
	if folder(ctx, root, interrupted) == nil {
		t.Fatal("folder ignored cancellation")
	}
	interrupted.Close()
}
func TestVault(t *testing.T) {
	dir := t.TempDir()
	root, documents := filepath.Join(dir, "Private"), filepath.Join(dir, "Documents")
	key := make([]byte, 32)
	rand.Read(key)
	v, err := openStore(root, documents, key)
	if err != nil {
		t.Fatal(err)
	}
	v.Paired = trust{Name: "Nome privado", Token: random(32)}
	v.Log = []entry{{Item: item{ID: random(16), Name: "Texto sigiloso", Kind: "text", Status: "waiting"}}}
	if err = v.save(); err != nil {
		t.Fatal(err)
	}
	copy, err := openStore(root, documents, key)
	if err != nil || copy.Paired != v.Paired || copy.pin != v.pin || copy.Log[0].Item.Status != "failed" {
		t.Fatal(err)
	}
	path := filepath.Join(root, "Library.dat")
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("Texto sigiloso")) || bytes.Contains(data, []byte(v.Paired.Token)) {
		t.Fatal("cleartext")
	}
	if _, err = openStore(root, documents, make([]byte, 32)); err == nil {
		t.Fatal("wrong key accepted")
	}
	data[len(data)-1] ^= 1
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = openStore(root, documents, key); err == nil {
		t.Fatal("compromised history accepted")
	}
}

func TestClearOnlyAfterSuccessfulSave(t *testing.T) {
	dir := t.TempDir()
	key := make([]byte, 32)
	rand.Read(key)
	v, err := openStore(filepath.Join(dir, "Private"), filepath.Join(dir, "Documents"), key)
	if err != nil {
		t.Fatal(err)
	}
	peer := trust{Name: "PC", Token: random(32)}
	id := random(16)
	v.Paired = peer
	v.Log = []entry{
		{Item: item{ID: id, Kind: "file", Name: "memo.txt", Status: "done", Out: true, Size: 2}, File: "memo.txt", Temporary: true},
		{Item: item{ID: random(16), Kind: "file", Status: "running"}},
	}
	cache := filepath.Join(v.sent, id)
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "memo.txt"), []byte("OK"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := v.save(); err != nil {
		t.Fatal(err)
	}
	staging := v.staging
	v.staging = filepath.Join(dir, "unavailable")
	for _, forget := range []bool{false, true} {
		if v.clear(forget) == nil || v.Paired != peer || len(v.Log) != 2 || v.path(v.Log[0]) == "" {
			t.Fatal("lost data after an unsuccessful save")
		}
	}
	v.staging = staging
	if err := v.clear(false); err != nil || v.Paired != peer || len(v.Log) != 1 || !v.Log[0].Item.busy() {
		t.Fatal("clear did not preserve the active transfer and pairing")
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatal("stale private copy")
	}
	if err := v.clear(true); err != nil {
		t.Fatal(err)
	}
	restored, err := openStore(v.root, v.documents, key)
	if err != nil || restored.Paired != (trust{}) || len(restored.Log) != 0 {
		t.Fatal("forgotten peer restored")
	}
}

func TestCancelPauseAndIntegrity(t *testing.T) {
	d := makeDevice(t)
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{engine: d.Engine, online: true, token: random(16), ctx: ctx, cancel: cancel}
	d.active = s
	tr := &transfer{session: s}
	n := int64(5)
	for _, scenario := range []string{"cancel", "wrongHash", "short", "overflow", "timeout", "done"} {
		id := random(16)
		if err := tr.receive(packet{K: "offer", ID: id, Name: "../arquivo.txt", Size: &n}); err != nil {
			t.Fatal(err)
		}
		if tr.incoming == nil {
			t.Fatal("offer failed")
		}
		tr.change(id, "pause", true)
		tr.tick(time.Now().Add(time.Hour))
		if tr.incoming == nil || tr.incoming.row.Item.Status != "paused" {
			t.Fatal("expired while paused")
		}
		tr.change(id, "resume", true)
		b := []byte("cinco")
		switch scenario {
		case "cancel":
			tr.change(id, "cancel", true)
		case "timeout":
			tr.tick(time.Now().Add(time.Hour))
		case "overflow":
			tr.receive(packet{ID: id, data: append(b, 1)})
		case "short":
			tr.receive(packet{ID: id, data: b[:2]})
			tr.receive(packet{K: "end", ID: id, SHA: digest(b[:2])})
		default:
			tr.receive(packet{ID: id, data: b})
			sum := digest(b)
			if scenario == "wrongHash" {
				sum = digest(nil)
			}
			tr.receive(packet{K: "end", ID: id, SHA: sum})
		}
		if tr.incoming != nil {
			t.Fatal(scenario)
		}
		if (d.Location(id) != "") != (scenario == "done") {
			t.Fatal("invalid publication", scenario)
		}
		want := 0
		if scenario == "done" {
			want = 1
		}
		if got := arrivals(d); len(got) != want {
			t.Fatalf("%s: unexpected notices %v", scenario, got)
		}
		entries, _ := os.ReadDir(d.staging)
		if len(entries) > 0 {
			t.Fatal("partial left behind", entries)
		}
	}
	files, err := os.ReadDir(d.documents)
	if err != nil || len(files) != 1 {
		t.Fatal("only verified copy expected")
	}
	if tr.receive(packet{K: "offer", ID: random(16), Name: "file"}) == nil {
		t.Fatal("missing size")
	}
	if tr.receive(packet{K: "text", ID: random(16), Text: strings.Repeat("👋", 2501)}) == nil {
		t.Fatal("too many UTF-16 code units")
	}
}
func TestPrivateCaptureUntilDelivered(t *testing.T) {
	d := makeDevice(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &session{engine: d.Engine, online: true, token: random(16), ctx: ctx, cancel: cancel, commands: make(chan command, 1)}
	d.active = s
	tr := &transfer{session: s}
	raw := append([]byte{255, 216, 255}, make([]byte, 36)...)
	for _, result := range []string{"cancel", "bad-digest", "success"} {
		d.captured(s, command{K: "capture", Type: "photo", Data: base64.StdEncoding.EncodeToString(raw)})
		if len(s.commands) != 1 {
			t.Fatal("missing capture")
		}
		tr.command(<-s.commands)
		j := tr.first()
		if files, err := os.ReadDir(d.documents); err != nil || len(files) != 0 {
			t.Fatal("capture became visible before confirmation")
		}
		id := j.row.Item.ID
		if result == "cancel" {
			tr.change(id, "cancel", true)
		} else {
			j.expected = digest(raw)
			sum := j.expected
			if result == "bad-digest" {
				sum = digest(nil)
			}
			if err := tr.receive(packet{ID: id, K: "done", SHA: sum}); err != nil {
				t.Fatal(err)
			}
		}
		if files, err := os.ReadDir(d.sent); err != nil || len(files) != 0 {
			t.Fatal("private copy remained")
		}
		if result == "success" {
			p := d.Location(id)
			b, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(raw, b) || filepath.Dir(p) != d.documents {
				t.Fatal("delivered copy missing from Files")
			}
		} else if d.Location(id) != "" {
			t.Fatal("unsent capture was published")
		}
	}
}
func TestClipsAndHistory(t *testing.T) {
	a, b := makeDevice(t), makeDevice(t)
	connectPair(t, a, b, true)
	sid, _, _ := a.snapshot()
	for _, format := range []string{"jpg", "webm", "m4a"} {
		raw := make([]byte, 96)
		rand.Read(raw)
		kind := "voice"
		switch format {
		case "webm":
			copy(raw, []byte{26, 69, 223, 163})
		case "m4a":
			copy(raw[4:], "ftyp")
		case "jpg":
			copy(raw, []byte{255, 216, 255})
			kind = "photo"
		}
		payload := base64.StdEncoding.EncodeToString(raw)
		a.post(object{"k": "capture", "type": kind, "sid": sid, "seconds": 12, "data": payload, "format": format})
		var id string
		until(t, "media "+format, func() bool {
			_, _, list := b.snapshot()
			for _, m := range list {
				if m.Status == "done" && m.SHA == digest(raw) && strings.HasSuffix(m.Name, "."+format) {
					id = m.ID
					return true
				}
			}
			return false
		})
		until(t, "sent capture "+format, func() bool {
			p := a.Location(id)
			buf, err := os.ReadFile(p)
			return filepath.Dir(p) == a.documents && err == nil && bytes.Equal(raw, buf)
		})
		if kind == "voice" {
			b.post(object{"k": "voice", "id": id})
			until(t, "playback", func() bool { return b.event("voice")["data"] == payload })
		}
	}
	a.post(object{"k": "capture", "sid": sid, "type": "photo", "data": "AAAA"})
	until(t, "invalid media rejected", func() bool { return a.event("captured")["ok"] == false })
	a.mu.Lock()
	for i := 0; i < 175; i++ {
		a.record(entry{Item: item{ID: random(16), Name: "local", Kind: "text", Status: "done"}})
	}
	a.mu.Unlock()
	_, _, list := a.snapshot()
	if len(list) != 150 {
		t.Fatal("limit")
	}
}
