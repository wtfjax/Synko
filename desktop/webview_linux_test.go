package main

import (
	"crypto/rand"
	"fmt"
	"os"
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
	page = strings.Replace(page, "</body>", "<script>"+`
    (() => {
        const poll=setInterval(()=>{
            const label=document.querySelector('.station .stationName');
            if (document.documentElement.dataset.platform!=='linux'||!label||!label.textContent.includes('Linux'))return;
            clearInterval(poll);
            if(!document.querySelector('[data-action=manual]')||!document.body.textContent.includes('Conectar por IP'))return;
            if(document.querySelector('.station').getBoundingClientRect().width < 150)return;
            window.webkit.messageHandlers.synko.postMessage(JSON.stringify({k:'pref',key:'color',value:'night'}));
            window.webkit.messageHandlers.synko.postMessage(JSON.stringify({k:'sync'}));
            const changed=setInterval(()=>{
                if (document.documentElement.dataset.theme!=='night')return;
                clearInterval(changed);
                window.webkit.messageHandlers.synko.postMessage(JSON.stringify({k:'pref',key:'motion',value:'off'}));
                window.webkit.messageHandlers.synko.postMessage(JSON.stringify({k:'sync'}));
            },100)
        },125);
    })();
    `+"</script></body>", 1)
	if old == page {
		t.Fatal("missing document body")
	}
	q := &queue{}
	var success, count atomic.Int32
	a, err := start(t.TempDir(), t.TempDir(), secret, func(raw string) {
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
	begin := time.Now()
	timer(250, purego.NewCallback(func(_ uintptr) int32 {
		if gui.win != 0 && (success.Load() == 1 || time.Since(begin) > 170*time.Second) {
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
	fmt.Println("SYNKO_WEBKIT_PASS")
}
