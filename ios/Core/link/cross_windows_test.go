package link

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The Windows side of desktop/tests/guest/network.py --windows. It talks to an
// isolated ARM64 Linux guest. Only its TCP transport is redirected through
// loopback. The guest uses the normal listeners on its virtual Ethernet NIC.
func TestWindowsLinuxGuest(t *testing.T) {
	port := os.Getenv("SYNKO_TEST_GUEST_PORT")
	if port == "" {
		t.Skip("requires the QEMU guest controller")
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n < 1024 {
		t.Fatal("invalid local port")
	}
	input := func(want string) {
		t.Helper()
		var command string
		if _, err := fmt.Scanln(&command); err != nil || command != want {
			t.Fatal("controller unavailable", err)
		}
	}
	d := makeNamed(t, "Windows")
	dial := func() {
		t.Helper()
		c, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", port), 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		d.startLocal(c, true)
	}
	fmt.Println("LAN_LISTENING")
	input("s")
	dial()
	until(t, "pairing", func() bool { _, code, _ := d.snapshot(); return len(code) == 8 })
	_, code, _ := d.snapshot()
	fmt.Println("LAN_CODE", code)
	input("c")
	d.post(object{"k": "approve", "code": code})
	until(t, "connected", func() bool { s, _, _ := d.snapshot(); return s != "" })
	sid, _, _ := d.snapshot()
	payload := func(name string) []byte { return bytes.Repeat([]byte("Synko • "+name+" ☀ \x00\x01\n"), 15111) }
	dir := t.TempDir()
	folder := filepath.Join(dir, "Intel")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Intel.bin")
	for _, path := range []string{file, filepath.Join(folder, "olá.txt")} {
		if err := os.WriteFile(path, payload("Intel"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d.send("Mensagem Intel")
	if !d.Import(sid, file, "", false) || !d.Import(sid, folder, "", true) {
		t.Fatal("import")
	}
	until(t, "bidirectional messages, files and folders", func() bool {
		for _, part := range []string{"Intel", "ARM"} {
			for _, name := range []string{"Mensagem " + part, part + ".bin", part + ".zip"} {
				if !d.has(name, "done", part == "Intel") {
					return false
				}
			}
		}
		return true
	})
	_, _, entries := d.snapshot()
	for _, e := range entries {
		if e.Out {
			continue
		}
		switch e.Name {
		case "ARM.bin":
			body, err := os.ReadFile(d.Location(e.ID))
			if err != nil || !bytes.Equal(body, payload("ARM")) || digest(body) != e.SHA {
				t.Fatal("file differs")
			}
		case "ARM.zip":
			z, err := zip.OpenReader(d.Location(e.ID))
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, f := range z.File {
				if !strings.HasSuffix(f.Name, "olá.txt") {
					continue
				}
				r, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(io.LimitReader(r, 1<<20))
				r.Close()
				if err != nil || !bytes.Equal(body, payload("ARM")) {
					t.Fatal("folder differs")
				}
				found = true
			}
			z.Close()
			if !found {
				t.Fatal("folder entry missing")
			}
		}
	}
	if list := arrivals(d); len(list) != 3 {
		t.Fatal("unexpected Windows alerts for text, file, ZIP", list)
	}
	fmt.Println("LAN_DATA_OK")
	input("r")
	d.post(object{"k": "disconnect"})
	until(t, "disconnect", d.idle)
	time.Sleep(2 * time.Second)
	dial()
	until(t, "reconnect", func() bool { s, _, _ := d.snapshot(); return s != "" && s != sid })
	d.send("Voltei Intel")
	until(t, "send after reconnect", func() bool { return d.has("Voltei Intel", "done", true) && d.has("Voltei ARM", "done", false) })
	if list := arrivals(d); len(list) != 4 || list[3]["body"] != "Nova mensagem" {
		t.Fatal("unexpected Windows alerts after reconnect", list)
	}
	fmt.Println("LAN_NOTICES_OK")
	fmt.Println("LAN_AGAIN_OK")
	input("e")
}
