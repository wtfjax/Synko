package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"

	"synko.local/iphone/link"
)

// LinkClient has already selected and extracted the compatible build.
func fastSpeechCPU() bool { return false }

// Only the native launcher can make a selection. WebView2 sends op=cmd
// envelopes that do not cross the native file chooser boundary.
func pick(_ *app, _ command) {}

func configureSpeech(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// The WinForms host owns clipboard and browser gestures.
func copyText(_ string) bool    { return false }
func openLink(_ *app, _ string) {}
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
		Voice, Model   string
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
	a.speech.binary, a.speech.modelDir = setup.Voice, setup.Model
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
