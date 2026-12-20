package link

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// tests/interop.ps1 builds the real 0.3 Session classes in an isolated folder.
// These tests speak TLS over loopback only. No GUI, LAN scan or real pairing.
func TestWindowsInterop(t *testing.T) {
	probe := os.Getenv("SYNKO_WINDOWS_PROBE")
	if probe == "" {
		t.Skip("run ios/tests/interop.ps1")
	}
	d := makeDevice(t)
	dir := t.TempDir()
	for _, round := range []string{"first", "again"} {
		func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			ln.SetDeadline(time.Now().Add(15 * time.Second))
			p := exec.CommandContext(ctx, probe, fmt.Sprint(ln.Addr().(*net.TCPAddr).Port), round)
			p.Env = append(os.Environ(), "SYNKO_TEST_DIR="+dir)
			r, w := launch(t, p)
			conn, err := ln.Accept()
			if err != nil {
				t.Fatal(err)
			}
			d.startLocal(conn, false)
			testPeer(t, p, r, w, d, round == "first")
		}()
	}
}
func TestAndroidInterop(t *testing.T) {
	for _, platform := range platforms {
		t.Run(platform, func(t *testing.T) { runTestAndroidInterop(t, platform) })
	}
}
func runTestAndroidInterop(t *testing.T, platform string) {
	path, cp := os.Getenv("SYNKO_JAVA"), os.Getenv("SYNKO_JAVA_CP")
	if path == "" || cp == "" {
		t.Skip("run ios/tests/interop.ps1")
	}
	d := makeNamed(t, platform)
	dir := t.TempDir()
	generated, err := newIdentity()
	if err != nil {
		t.Fatal(err)
	}
	k, err := x509.ParsePKCS1PrivateKey(generated.Key)
	if err != nil {
		t.Fatal(err)
	}
	saveTestKey(t, dir, k, generated.DER)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p := exec.CommandContext(ctx, path, "-Xmx64m", "-Dfile.encoding=UTF-8", "-cp", cp, "br.com.synko.previa.AndroidProbe", dir)
	r, w := launch(t, p)
	if !r.Scan() {
		t.Fatal("Android socket not ready")
	}
	port, err := strconv.Atoi(r.Text())
	if err != nil || port < 1024 || port > 65535 {
		t.Fatal("bad local test port")
	}
	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), time.Second*5)
	if err != nil {
		t.Fatal(err)
	}
	d.startLocal(conn, true)
	testPeer(t, p, r, w, d, true)
	if d.event("state")["known"] != true || d.Paired.Pin != digest(generated.DER) {
		t.Fatal("Android identity")
	}
}
func TestAndroidInitiates(t *testing.T) {
	for _, platform := range platforms {
		t.Run(platform, func(t *testing.T) { runTestAndroidInitiates(t, platform) })
	}
}
func runTestAndroidInitiates(t *testing.T, platform string) {
	path, cp := os.Getenv("SYNKO_JAVA"), os.Getenv("SYNKO_JAVA_CP")
	if path == "" || cp == "" {
		t.Skip("run ios/tests/interop.ps1")
	}
	d := makeNamed(t, platform)
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p := exec.CommandContext(ctx, path, "-Xmx64m", "-Dfile.encoding=UTF-8", "-cp", cp, "br.com.synko.previa.AndroidProbe", "-", fmt.Sprint(ln.Addr().(*net.TCPAddr).Port))
	r, w := launch(t, p)
	for round := 0; round < 2; round++ {
		ln.SetDeadline(time.Now().Add(20 * time.Second))
		conn, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		d.startLocal(conn, false)
		testPeer(t, p, r, w, d, round == 0)
	}
}
func saveTestKey(t *testing.T, dir string, k *rsa.PrivateKey, cert []byte) {
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "temporary.pk8"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "test.der"), cert, 0600); err != nil {
		t.Fatal(err)
	}
}
func launch(t *testing.T, p *exec.Cmd) (*bufio.Scanner, func(string)) {
	t.Helper()
	p.Stderr = os.Stderr
	stdout, err := p.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := p.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if p.ProcessState == nil {
			_ = p.Process.Kill()
			_ = p.Wait()
		}
	})
	return bufio.NewScanner(stdout), func(v string) {
		if _, err := fmt.Fprintln(in, v); err != nil {
			t.Fatal(err)
		}
	}
}
func testPeer(t *testing.T, p *exec.Cmd, r *bufio.Scanner, w func(string), d *device, fresh bool) {
	t.Helper()
	if fresh {
		if !r.Scan() {
			t.Fatal("missing peer confirmation")
		}
		code := strings.TrimPrefix(r.Text(), "\ufeff")
		until(t, "code on iPhone", func() bool { _, local, _ := d.snapshot(); return local != "" })
		_, local, _ := d.snapshot()
		if len(code) != 8 || local != code {
			t.Fatal("pairing codes differ")
		}
		d.post(object{"k": "approve", "code": code})
		w("approve")
	}
	until(t, "native peer online", func() bool { sid, _, _ := d.snapshot(); return sid != "" })
	d.send("Olá do iPhone 👋")
	input := make([]byte, 262431)
	for i := range input {
		input[i] = byte(i % 251)
	}
	if fresh {
		sid, _, _ := d.snapshot()
		path := filepath.Join(t.TempDir(), "iPhone.bin")
		if err := os.WriteFile(path, input, 0600); err != nil {
			t.Fatal(err)
		}
		if !d.Import(sid, path, "", false) {
			t.Fatal("local selection failed")
		}
	}
	if !r.Scan() || r.Text() != "ok" {
		t.Fatalf("peer did not confirm: %q", r.Text())
	}
	until(t, "peer text", func() bool {
		return d.has("Do outro lado ✓", "done", false) && d.has("Olá do iPhone 👋", "done", true)
	})
	if fresh {
		until(t, "native bidirectional files", func() bool { return d.has("peer.bin", "done", false) && d.has("iPhone.bin", "done", true) })
		_, _, items := d.snapshot()
		for _, m := range items {
			if m.Kind != "file" {
				continue
			}
			data, err := os.ReadFile(d.Location(m.ID))
			if err != nil || !bytes.Equal(data, input) || m.SHA != digest(input) {
				t.Fatal("file mismatch", m.Name)
			}
		}
	}
	want := 2
	if !fresh {
		want = 3
	}
	until(t, "inbound alerts only", func() bool { return len(arrivals(d)) >= want })
	if got := arrivals(d); len(got) != want || got[0]["body"] != "Nova mensagem" ||
		got[1]["body"] != "Arquivo recebido" || (!fresh && got[2]["body"] != "Nova mensagem") {
		t.Fatalf("incorrect notifications for %s: %v", d.platform, got)
	}
	w("close")
	if fresh && len(p.Args) > 2 && p.Args[len(p.Args)-2] == "-" {
		until(t, "Android client closed", d.idle)
		return
	}
	if err := p.Wait(); err != nil {
		t.Fatal(err)
	}
	until(t, "peer closed", d.idle)
}
