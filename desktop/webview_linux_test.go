package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ebitengine/purego"
)

// Native integration check, run on a disposable X display. No LAN listener,
// account or application profile is used, even when a display is available.
func TestLinuxWebKit(t *testing.T) {
	if os.Getenv("SYNKO_HEADLESS_TEST") != "1" {
		t.Skip("use an isolated virtual display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	gtk, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	var timer func(uint32, uintptr, uintptr) uint32
	var destroy func(uintptr)
	purego.RegisterLibFunc(&timer, gtk, "g_timeout_add")
	purego.RegisterLibFunc(&destroy, gtk, "gtk_widget_destroy")
	secret := make([]byte, 32)
	rand.Read(secret)
	old := page
	defer func() { page = old }()
	// Report the last UI checkpoint if a virtual display times out. Keep
	// the diagnostic channel entirely separate from application commands.
	kit, err := purego.Dlopen("libwebkit2gtk-4.1.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	var viewTitle func(uintptr) string
	purego.RegisterLibFunc(&viewTitle, kit, "webkit_web_view_get_title")
	page = strings.Replace(page, "<head>", `<head><script>
		addEventListener('error', e => {document.title = 'script error ' + e.lineno + ' ' + e.message;});
	</script>`, 1)
	page = strings.Replace(page, "</body>", "<script>"+`
    (() => {
        const poll=setInterval(()=>{
            const label=document.querySelector('.station .stationName');
            if (document.documentElement.dataset.platform!=='linux'||!label||!label.textContent.includes('Linux'))return;
            clearInterval(poll);
            document.title='ready';
            if(!document.querySelector('[data-action=manual]')||!document.body.textContent.includes('Conectar por IP'))return;
            if(document.querySelector('.station').getBoundingClientRect().width < 150)return;
            window.webkit.messageHandlers.synko.postMessage(JSON.stringify({k:'pref',key:'color',value:'night'}));
            window.webkit.messageHandlers.synko.postMessage(JSON.stringify({k:'sync'}));
            const changed=setInterval(()=>{
                if (document.documentElement.dataset.theme!=='night')return;
                clearInterval(changed);
                document.title='night';
                window.webkit.messageHandlers.synko.postMessage(JSON.stringify({k:'pref',key:'motion',value:'off'}));
                window.webkit.messageHandlers.synko.postMessage(JSON.stringify({k:'sync'}));
            },100)
        },125);
    })();
    `+"</script></body>", 1)
	if old == page {
		t.Fatal("missing document body")
	}
	// Clipboard access is opt-in even in headless tests. Only enable this on
	// a disposable display with no clipboard shared with the host.
	chat := os.Getenv("SYNKO_GUEST_CHAT_TEST") == "1"
	var clipboardText func(uintptr) *byte
	if chat {
		purego.RegisterLibFunc(&clipboardText, gtk, "gtk_clipboard_wait_for_text")
		page = strings.Replace(page, "</body>", "<script>"+`
		(() => {
			let step = 0;
			const poll = setInterval(() => {
				const mic = document.querySelector('.micBtn');
				const field = document.querySelector('#message');
				const link = document.querySelector('.messageLink');
				const copy = document.querySelector('.copyMessage');
				if (!document.title.startsWith('script error') && (mic || link)) {
					document.title = ['chat',step,mic?.dataset.phase,field?.value.length,!!link,!!copy,
						link?.href === 'https://example.org/test?a=1&b=2',document.visibilityState].join(' ');
				}
				if (!mic || !field || !link || !copy || link.href !== 'https://example.org/test?a=1&b=2') return;
				if (step === 0) {
					step = 1;
					field.value = 'Rascunho: ';
					field.focus();
					field.setSelectionRange(field.value.length,field.value.length);
					field.dispatchEvent(new Event('input', {bubbles:true}));
					mic.click();
				} else if (step === 1 && mic.dataset.phase === 'live') {
					if (!document.querySelector('.sendBtn').disabled || /gravando|abrindo microfone/i.test(document.body.innerText)) return;
					step = 2;
					mic.click();
				} else if (step === 2 && mic.dataset.phase === 'idle' &&
					field.value === 'Rascunho: Olá! Tudo bem?' && !document.querySelector('.sendBtn').disabled) {
					clearInterval(poll);
					copy.click();
				}
			}, 100);
		})();
		`+"</script></body>", 1)
	}
	q := &queue{}
	var success, count, copied atomic.Int32
	a, err := start(t.TempDir(), t.TempDir(), secret, func(raw string) {
		if strings.Contains(raw, `"k":"dictation"`) {
			fmt.Println("Simulated input", raw)
		}
		if strings.Contains(raw, `"k":"copied"`) {
			copied.Store(1)
		}
		if strings.Contains(raw, "\"k\":\"prefs\"") {
			count.Add(1)
			if strings.Contains(raw, "\"motion\":\"off\"") && strings.Contains(raw, "\"color\":\"night\"") {
				success.Store(1)
			}
		}
		q.push(raw)
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	if chat {
		t.Setenv("SYNKO_FAKE_MIC", "1")
		a.speech.binary, err = os.Executable() // TestMain only, no audio capture.
		if err != nil {
			t.Fatal(err)
		}
		a.speech.modelDir = t.TempDir()
		fakeModel := filepath.Join(a.speech.modelDir, "ggml-base-q5_1.bin")
		if err = os.WriteFile(fakeModel, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err = os.Truncate(fakeModel, 59707625); err != nil {
			t.Fatal(err)
		}
	}
	const sample = "Ação 📷\nhttps://example.org/test?a=1&b=2."
	var sentFixture, readBack bool
	var checkpoint string
	// A software-emulated guest can spend minutes loading the first frame.
	// Give subsequent checkpoints their own timeout under the test deadline.
	phaseStart := time.Now()
	timer(250, purego.NewCallback(func(_ uintptr) int32 {
		if gui.win == 0 {
			return 1
		}
		if gui.web != 0 {
			if title := viewTitle(gui.web); title != checkpoint {
				checkpoint = title
				phaseStart = time.Now()
				fmt.Println("WebKit", checkpoint)
			}
		}
		if chat && success.Load() == 1 && !sentFixture {
			sentFixture = true
			a.view.Lock()
			a.sid = "fixture"
			a.view.Unlock()
			a.emit(map[string]any{"k": "state", "state": "online", "known": true, "sid": "fixture",
				"peer": "Android", "platform": "Linux", "contact": strings.Repeat("1", 32), "mode": "Wi-Fi local"})
			a.emit(map[string]any{"k": "item", "item": map[string]any{"id": strings.Repeat("a", 32),
				"kind": "text", "s": "done", "name": sample, "at": time.Now().UnixMilli(), "out": false}})
		}
		if chat && copied.Load() == 1 {
			board := gui.clipboard(gui.atom("CLIPBOARD", 0))
			readBack = board != 0 && takeString(clipboardText(board)) == sample
		}
		if success.Load() == 1 && (!chat || copied.Load() == 1) || time.Since(phaseStart) > 170*time.Second {
			destroy(gui.win)
			return 0
		}
		return 1
	}), 0)
	fmt.Println("GTK: loading bundled HTML")
	if err := window(a, q); err != nil {
		t.Fatal(err)
	}
	if success.Load() != 1 {
		t.Fatal("view did not round-trip preferences", count.Load())
	}
	if chat {
		if !sentFixture || !readBack {
			t.Fatal("WebKit/GTK chat failed", checkpoint, sentFixture, copied.Load(), readBack)
		}
		fmt.Println("SYNKO_CHAT_PASS: link, simulated microphone, editable draft, Unicode clipboard")
	}
	fmt.Println("SYNKO_WEBKIT_PASS")
}
