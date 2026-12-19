//go:build !ios

package link

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// SelfTest is intentionally closed to input. It runs two production engines
// with independent fresh credentials inside a new private temporary folder.
// No packet can leave the process. It never touches the real profile.
func SelfTest(platform string) error {
	root, err := os.MkdirTemp("", "synko-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	makePeer := func(tag string) (*Engine, error) {
		key := make([]byte, 32)
		rand.Read(key)
		e, err := NewDevice(filepath.Join(root, tag, "private"), filepath.Join(root, tag, "inbox"), key, platform, nil)
		if err == nil {
			e.SetNetwork(true, "")
		}
		return e, err
	}
	a, err := makePeer("a")
	if err != nil {
		return err
	}
	defer a.SetNetwork(false, "")
	b, err := makePeer("b")
	if err != nil {
		return err
	}
	defer b.SetNetwork(false, "")
	post := func(e *Engine, m object) { v, _ := json.Marshal(m); e.Post(string(v)) }
	state := func(e *Engine) (sid, code string) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.active == nil {
			return
		}
		if e.active.online {
			sid = e.active.token
		}
		return sid, e.active.code
	}
	present := func(e *Engine, name string, out bool) string {
		e.mu.Lock()
		defer e.mu.Unlock()
		for _, y := range e.Log {
			if y.Item.Status == "done" && y.Item.Name == name && y.Item.Out == out {
				return y.Item.ID
			}
		}
		return ""
	}
	wait := func(step string, f func() bool) error {
		end := time.Now().Add(45 * time.Second)
		for time.Now().Before(end) {
			if f() {
				return nil
			}
			time.Sleep(15 * time.Millisecond)
		}
		return fmt.Errorf("autoteste interrompido em %s", step)
	}
	attach := func(e *Engine, conn net.Conn, client bool) {
		e.mu.Lock()
		defer e.mu.Unlock()
		ctx, cancel := context.WithCancel(context.Background())
		s := &session{engine: e, ctx: ctx, cancel: cancel, token: random(16), client: client,
			local: "127.0.0.1", remote: "127.0.0.1", commands: make(chan command, 96), answer: make(chan bool, 1)}
		e.active = s
		e.enabled = true
		go s.run(conn, e.Paired)
	}
	folder := filepath.Join(root, "Pasta")
	if err = os.Mkdir(folder, 0700); err != nil {
		return err
	}
	payload := make([]byte, 131433)
	rand.Read(payload)
	name := "Café 01.bin"
	file := filepath.Join(folder, name)
	if err = os.WriteFile(file, payload, 0600); err != nil {
		return err
	}
	for round := 0; round < 2; round++ {
		x, y := net.Pipe()
		attach(a, x, true)
		attach(b, y, false)
		if round == 0 {
			if err = wait("confirmação", func() bool { _, x := state(a); _, y := state(b); return len(x) == 8 && x == y }); err != nil {
				return err
			}
			_, code := state(a)
			for _, e := range []*Engine{a, b} {
				post(e, object{"k": "approve", "code": code})
			}
		}
		if err = wait("vínculo", func() bool { x, _ := state(a); y, _ := state(b); return x != "" && y != "" }); err != nil {
			return err
		}
		left, _ := state(a)
		right, _ := state(b)
		msg := "Conexão " + random(4)
		post(a, object{"k": "text", "text": msg, "sid": left})
		post(b, object{"k": "text", "text": "✓ " + msg, "sid": right})
		if err = wait("mensagens", func() bool {
			return present(a, msg, true) != "" && present(b, msg, false) != "" && present(a, "✓ "+msg, false) != "" && present(b, "✓ "+msg, true) != ""
		}); err != nil {
			return err
		}
		if round == 0 {
			if !a.Import(left, file, "", false) || !b.Import(right, folder, "", true) {
				return fmt.Errorf("falha ao preparar o arquivo de verificação")
			}
			zipname := "Pasta.zip"
			if err = wait("transferência", func() bool {
				return present(a, name, true) != "" && present(b, name, false) != "" && present(b, zipname, true) != "" && present(a, zipname, false) != ""
			}); err != nil {
				return err
			}
			copy, err := os.ReadFile(b.Location(present(b, name, false)))
			if err != nil || digest(copy) != digest(payload) {
				return fmt.Errorf("arquivo alterado")
			}
			z, err := zip.OpenReader(a.Location(present(a, zipname, false)))
			if err != nil {
				return err
			}
			defer z.Close()
			if len(z.File) != 1 || z.File[0].Name != name {
				return fmt.Errorf("pasta alterada")
			}
			f, err := z.File[0].Open()
			if err != nil {
				return err
			}
			got, err := io.ReadAll(f)
			f.Close()
			if err != nil || !bytes.Equal(got, payload) {
				return fmt.Errorf("conteúdo alterado")
			}
		}
		for _, e := range []*Engine{a, b} {
			post(e, object{"k": "disconnect"})
		}
	}
	return nil
}
