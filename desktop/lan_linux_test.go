package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Used only by the two offline QEMU guests. No override of the network
// selector, listeners, discovery implementation or pairing code.
func TestVirtualLAN(t *testing.T) {
	if os.Getenv("SYNKO_ISOLATED_LAN") != "guest" {
		t.Skip("needs both test guests")
	}
	client := runtime.GOARCH == "amd64"
	mine, other := "10.86.7.12", "10.86.7.11"
	me, peer := "ARM", "Intel"
	if client {
		mine, other = other, mine
		me, peer = peer, me
	}
	if networks() != mine+"/24" {
		t.Fatal("unexpected interfaces", networks())
	}
	type msg struct {
		Body, Contact                   string
		K, State, Code, Sid, Addr, Text string
		Items                           []struct{ IP, Name string }
		Item                            struct {
			ID, Name, S string
			Out         bool
		}
	}
	events := make(chan msg, 512)
	notify := func(raw string) {
		var m msg
		if json.Unmarshal([]byte(raw), &m) == nil {
			if m.K == "state" {
				fmt.Println("LAN_STATE", m.State)
			}
			events <- m
		}
	}
	secret := make([]byte, 32)
	rand.Read(secret)
	dir := t.TempDir()
	a, err := start(filepath.Join(dir, "user"), filepath.Join(dir, "docs"), secret, notify, true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	command := func(k string, data ...string) {
		obj := map[string]string{"k": k}
		for i := 0; i < len(data); i += 2 {
			obj[data[i]] = data[i+1]
		}
		raw, _ := json.Marshal(obj)
		a.command(string(raw))
	}
	notices := map[string]int{}
	wait := func(name string, test func(msg) bool) msg {
		t.Helper()
		deadline := time.After(85 * time.Second)
		for {
			select {
			case ev := <-events:
				if ev.K == "arrival" {
					if len(ev.Contact) != 32 {
						t.Fatal("missing contact")
					}
					notices[ev.Body]++
				}
				if ev.K == "toast" {
					t.Log(ev.Text)
				}
				if test(ev) {
					return ev
				}
			case <-deadline:
				t.Fatal("timeout", name)
			}
		}
	}
	command("sync")
	wait("listener", func(m msg) bool { return m.K == "state" && m.Addr == mine && m.State == "idle" })
	fmt.Println("LAN_LISTENING")
	input := func(expected string) {
		var word string
		if _, err := fmt.Scanln(&word); err != nil || word != expected[:1] {
			t.Fatal("private lab controller unavailable", err)
		}
	}
	input("start")
	if client {
		var seen bool
		for i := 0; i < 4 && !seen; i++ {
			command("scan")
			devices := wait("scan", func(m msg) bool { return m.K == "nearby" })
			for _, d := range devices.Items {
				if d.IP == other && strings.HasPrefix(d.Name, "Linux ") {
					seen = true
				}
			}
		}
		if !seen {
			t.Fatal("missing Linux peer over UDP")
		}
		fmt.Println("LAN_FOUND")
		command("connect", "ip", other)
	}
	pair := wait("first contact", func(m msg) bool { return m.K == "state" && m.State == "pair" })
	fmt.Println("LAN_CODE", pair.Code)
	input("confirm")
	command("approve", "code", pair.Code)
	online := func(m msg) bool { return m.K == "state" && m.State == "online" && m.Sid != "" }
	first := wait("online", online)
	blob := func(name string) []byte { return bytes.Repeat([]byte("Synko • "+name+" ☀ \x00\x01\n"), 15111) }
	f := filepath.Join(dir, me+".bin")
	if err := os.WriteFile(f, blob(me), 0600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, me)
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "olá.txt"), blob(me), 0600); err != nil {
		t.Fatal(err)
	}
	command("text", "sid", first.Sid, "text", "Mensagem "+me)
	a.choose(first.Sid, []string{f}, false)
	a.choose(first.Sid, []string{folder}, true)
	done := map[string]bool{}
	wait("all messages and files", func(m msg) bool {
		if m.K != "item" {
			return false
		}
		item := m.Item
		if item.S == "failed" || item.S == "cancelled" {
			t.Fatal("item delivery", item.Name, item.S)
		}
		if item.S != "done" {
			return false
		}
		owner := me
		if !item.Out {
			owner = peer
		}
		if item.Name == owner+".bin" {
			data, err := os.ReadFile(a.engine.Location(item.ID))
			if err != nil || !bytes.Equal(blob(owner), data) {
				t.Fatal("file mismatch", err)
			}
		} else if item.Name == owner+".zip" {
			zipfile, err := zip.OpenReader(a.engine.Location(item.ID))
			if err != nil {
				t.Fatal(err)
			}
			defer zipfile.Close()
			found := false
			for _, entry := range zipfile.File {
				if !strings.HasSuffix(entry.Name, "olá.txt") {
					continue
				}
				r, err := entry.Open()
				if err != nil {
					t.Fatal(err)
				}
				b, err := io.ReadAll(r)
				r.Close()
				if err != nil || !bytes.Equal(b, blob(owner)) {
					t.Fatal("ZIP data mismatch", err)
				}
				found = true
			}
			if !found {
				t.Fatal("folder content missing")
			}
		} else if item.Name != "Mensagem "+owner {
			t.Fatal("unexpected filename", item.Name)
		}
		done[item.Name] = true
		return len(done) == 6
	})
	if len(notices) != 2 || notices["Nova mensagem"] != 1 || notices["Arquivo recebido"] != 2 {
		t.Fatal("unexpected text, file or ZIP alert count", notices)
	}
	fmt.Println("LAN_DATA_OK")
	input("reconnect")
	fmt.Println("LAN_RESET")
	if client {
		command("disconnect")
		wait("off", func(m msg) bool { return m.State == "off" })
		time.Sleep(2 * time.Second)
		command("wake")
	}
	again := wait("trusted peer", online)
	if again.Sid == first.Sid {
		t.Fatal("stale session")
	}
	command("text", "sid", again.Sid, "text", "Voltei "+me)
	sent, got := false, false
	wait("after reconnect", func(m msg) bool {
		if m.K == "item" && m.Item.S == "done" {
			if m.Item.Out && m.Item.Name == "Voltei "+me {
				sent = true
			}
			if !m.Item.Out && m.Item.Name == "Voltei "+peer {
				got = true
			}
		}
		return sent && got
	})
	if len(notices) != 2 || notices["Nova mensagem"] != 2 || notices["Arquivo recebido"] != 2 {
		t.Fatal("unexpected alerts after reconnection", notices)
	}
	fmt.Println("LAN_NOTICES_OK")
	fmt.Println("LAN_AGAIN_OK")
	input("exit")
}
