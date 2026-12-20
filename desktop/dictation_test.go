package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Child of TestDictationLifecycle. Use only the control pipe, never hardware.
// A process started without the marker from t.Setenv cannot enter this path.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--capture" && os.Getenv("SYNKO_FAKE_MIC") == "1" {
		fmt.Println("live")
		var msg [1]byte
		if _, err := io.ReadFull(os.Stdin, msg[:]); err != nil || msg[0] != 's' {
			os.Exit(3)
		}
		fmt.Println("working")
		fmt.Println("text:Olá! Tudo bem?")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestDictationLifecycle(t *testing.T) {
	t.Setenv("SYNKO_FAKE_MIC", "1")
	root := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan string, 16)
	a := &app{sid: "first", notify: func(s string) { events <- s }}
	a.speech.binary = exe
	a.speech.modelDir = root
	defer a.speech.suspend(true)
	fire := func(action, id, sid string) {
		b, _ := json.Marshal(command{K: "dictate", Type: action, ID: id, Sid: sid})
		a.command(string(b))
	}
	expect := func(id, phase, words, reason string) {
		t.Helper()
		select {
		case line := <-events:
			var msg map[string]string
			if json.Unmarshal([]byte(line), &msg) != nil || msg["k"] != "dictation" || msg["id"] != id || msg["phase"] != phase || msg["text"] != words || msg["error"] != reason {
				t.Fatalf("wanted %s %s, got %s", id, phase, line)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("missing %s %s", id, phase)
		}
	}
	fire("start", "a", "wrong")
	expect("a", "cancelled", "", "")
	fire("start", "b", "first")
	expect("b", "failed", "", "model")
	model := filepath.Join(root, "ggml-base-q5_1.bin")
	if err = os.WriteFile(model, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(model, 59707625); err != nil {
		t.Fatal(err)
	}
	fire("start", "c", "first")
	expect("c", "live", "", "")
	fire("start", "d", "first")
	expect("d", "failed", "", "busy")
	fire("stop", "other", "first")
	fire("stop", "c", "first")
	expect("c", "working", "", "")
	expect("c", "text", "Olá! Tudo bem?", "")
	for _, way := range []string{"cancel", "suspend", "change"} {
		fire("start", way, "first")
		expect(way, "live", "", "")
		if way == "change" {
			a.view.Lock()
			a.sid = "second"
			a.view.Unlock()
			a.speech.keepSession("second")
		} else {
			fire(way, way, "first")
		}
		fire("stop", way, "first")
		a.speech.mu.Lock()
		stopped := a.speech.current == nil
		a.speech.mu.Unlock()
		if !stopped {
			t.Fatal("microphone still in use:", way)
		}
	}
	// A very fast stop may arrive before the helper process starts.
	fire("start", "quick", "second")
	fire("stop", "quick", "second")
	expect("quick", "live", "", "")
	expect("quick", "working", "", "")
	expect("quick", "text", "Olá! Tudo bem?", "")
	if len(events) != 0 {
		t.Fatal("late event from earlier session")
	}
	// No link engine is configured. Forwarding a recording here would panic.
	a.command("{\"k\":\"capture\",\"type\":\"audio\",\"sid\":\"second\"}")
}

func TestChatLink(t *testing.T) {
	for _, u := range []string{"https://www.example.org/ol%C3%A1?q=x&b=1", "http://192.168.0.1:5000/", "https://[::1]/"} {
		if !webLink(u) {
			t.Errorf("valid link rejected: %s", u)
		}
	}
	for _, u := range []string{"file:///etc/hosts", "data:text/plain,test", "javascript:3", "http:site", "https://a@example.net", "https://example.org\\folder", "https:///file", "https://a.com\n"} {
		if webLink(u) {
			t.Errorf("unsafe link accepted: %s", u)
		}
	}
}
