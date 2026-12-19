package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"synko.local/iphone/link"
)

// Only the native launcher can make a selection. WebView2 sends op=cmd
// envelopes that do not cross the native file chooser boundary.
func pick(_ *app, _ command) {}
func reveal(a *app, file string) {
	if file == "" {
		return
	}
	go func() {
		explorer := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
		if exec.Command(explorer, "/select,", file).Run() != nil {
			a.toast("Abra a pasta Synko em Downloads para localizar o arquivo.")
		}
	}()
}
func runNative() error {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 64<<10), 16<<20)
	if !in.Scan() {
		return in.Err()
	}
	var setup struct {
		Op, Root, Docs string
		Key            []byte
		Profiles       []link.WindowsProfile
		Test           bool
	}
	if json.Unmarshal(in.Bytes(), &setup) != nil || setup.Op != "start" || len(setup.Key) != 32 {
		return fmt.Errorf("inicialização inválida")
	}
	if err := link.CopyWindowsProfiles(setup.Root, setup.Docs, setup.Key, setup.Profiles); err != nil {
		return err
	}
	var mu sync.Mutex
	a, err := start(setup.Root, setup.Docs, setup.Key, func(s string) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintln(os.Stdout, s)
	}, !setup.Test)
	clear(setup.Key)
	setup.Profiles = nil
	if err != nil {
		return err
	}
	defer a.close()
	a.emit(map[string]string{"k": "started", "version": version})
	for in.Scan() {
		var c struct {
			Op, Sid string
			Value   json.RawMessage
			Paths   []string
			Folder  bool
		}
		if json.Unmarshal(in.Bytes(), &c) != nil {
			continue
		}
		switch c.Op {
		case "cmd":
			a.command(string(c.Value))
		case "choose":
			a.choose(c.Sid, c.Paths, c.Folder)
		case "close":
			return nil
		}
	}
	return in.Err()
}
