package main

import (
	"errors"
	"os/exec"
	"strings"
	"structs"
	"syscall"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type ns = objc.ID

func fastSpeechCPU() bool {
	basic, _ := syscall.Sysctl("machdep.cpu.features")
	ext, _ := syscall.Sysctl("machdep.cpu.leaf7_features")
	flags := " " + basic + " "
	return strings.Contains(" "+ext+" ", " AVX2 ") && strings.Contains(flags, " FMA ") && strings.Contains(flags, " F16C ")
}

type point struct {
	_    structs.HostLayout
	X, Y float64
}
type dimensions struct {
	_             structs.HostLayout
	Width, Height float64
}
type rectangle struct {
	_      structs.HostLayout
	Origin point
	Size   dimensions
}

var mac struct {
	web, win        ns
	picking, loaded bool
	alerts          *macAlerts
}

func send(o ns, name string, args ...any) ns {
	return o.Send(objc.RegisterName(name), args...)
}
func klass(s string) ns    { return ns(objc.GetClass(s)) }
func nsString(s string) ns { return send(klass("NSString"), "stringWithUTF8String:", s) }
func stringOf(o ns) string {
	if o == 0 || !objc.Send[bool](o, objc.RegisterName("isKindOfClass:"), klass("NSString")) {
		return ""
	}
	return objc.Send[string](o, objc.RegisterName("UTF8String"))
}
func pick(a *app, c command) {
	if mac.picking {
		return
	}
	mac.picking = true
	defer func() { mac.picking = false }()
	panel := send(klass("NSOpenPanel"), "openPanel")
	dir := c.Type == "folder"
	send(panel, "setCanChooseDirectories:", dir)
	send(panel, "setCanChooseFiles:", !dir)
	send(panel, "setResolvesAliases:", false)
	send(panel, "setAllowsMultipleSelection:", !dir)
	send(panel, "setPrompt:", nsString("Enviar"))
	if dir {
		send(panel, "setMessage:", nsString("Escolha uma pasta para enviar como ZIP."))
	}
	if send(panel, "runModal") != 1 {
		return
	}
	urls := send(panel, "URLs")
	count := send(urls, "count")
	if count > 40 {
		a.toast("Escolha até 40 itens por vez.")
		return
	}
	paths := []string{}
	for i := ns(0); i < count; i++ {
		url := send(urls, "objectAtIndex:", i)
		if objc.Send[bool](url, objc.RegisterName("isFileURL")) {
			paths = append(paths, stringOf(send(url, "path")))
		}
	}
	a.choose(c.Sid, paths, dir)
}
func copyText(text string) bool {
	board := send(klass("NSPasteboard"), "generalPasteboard")
	send(board, "clearContents")
	return objc.Send[bool](board, objc.RegisterName("setString:forType:"), nsString(text), nsString("public.utf8-plain-text"))
}
func openLink(a *app, url string) {
	go func() {
		if exec.Command("/usr/bin/open", url).Run() != nil {
			a.toast("Não consegui abrir o link no navegador.")
		}
	}()
}
func reveal(a *app, file string) {
	args := []string{a.docs}
	if file != "" {
		args = []string{"-R", file}
	}
	go func() {
		if exec.Command("/usr/bin/open", args...).Run() != nil {
			a.toast("Confira a pasta Synko em Downloads.")
		}
	}()
}
func menus(app ns) {
	bar := send(klass("NSMenu"), "new")
	add := func(title string, items [][3]string) {
		top := send(klass("NSMenuItem"), "new")
		menu := send(send(klass("NSMenu"), "alloc"), "initWithTitle:", nsString(title))
		send(bar, "addItem:", top)
		send(top, "setSubmenu:", menu)
		for _, row := range items {
			it := send(send(klass("NSMenuItem"), "alloc"), "initWithTitle:action:keyEquivalent:",
				nsString(row[0]), objc.RegisterName(row[1]), nsString(row[2]))
			send(menu, "addItem:", it)
			send(it, "release")
		}
		send(menu, "release")
		send(top, "release")
	}
	add("Synko", [][3]string{{"Sobre o Synko", "orderFrontStandardAboutPanel:", ""}, {"Ocultar Synko", "hide:", "h"}, {"Encerrar Synko", "terminate:", "q"}})
	add("Editar", [][3]string{{"Desfazer", "undo:", "z"}, {"Refazer", "redo:", "Z"}, {"Recortar", "cut:", "x"}, {"Copiar", "copy:", "c"}, {"Colar", "paste:", "v"}, {"Selecionar tudo", "selectAll:", "a"}})
	add("Janela", [][3]string{{"Minimizar", "performMiniaturize:", "m"}, {"Fechar", "performClose:", "w"}})
	send(app, "setMainMenu:", bar)
	send(bar, "release")
}
func ownPage() bool {
	if mac.web == 0 {
		return false
	}
	url := send(mac.web, "URL")
	return url == 0 || stringOf(send(url, "absoluteString")) == "about:blank"
}
func window(a *app, q *queue) error {
	for _, name := range []string{"Cocoa", "WebKit"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			return err
		}
	}
	pool := send(klass("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	app := send(klass("NSApplication"), "sharedApplication")
	if app == 0 || klass("WKWebView") == 0 {
		return errors.New("WebKit indisponível")
	}
	send(app, "setActivationPolicy:", 0)
	menus(app)
	frame := rectangle{Size: dimensions{Width: 1110, Height: 728}}
	config := send(klass("WKWebViewConfiguration"), "new")
	send(config, "setWebsiteDataStore:", send(klass("WKWebsiteDataStore"), "nonPersistentDataStore"))
	handler := send(config, "userContentController")
	methods := []objc.MethodDef{
		{Cmd: objc.RegisterName("applicationShouldTerminateAfterLastWindowClosed:"), Fn: func(ns, objc.SEL, ns) bool { return true }},
		{Cmd: objc.RegisterName("applicationWillTerminate:"), Fn: func(ns, objc.SEL, ns) { a.close() }},
		{Cmd: objc.RegisterName("applicationDidHide:"), Fn: func(ns, objc.SEL, ns) { a.suspendInput() }},
		{Cmd: objc.RegisterName("windowDidMiniaturize:"), Fn: func(ns, objc.SEL, ns) { a.suspendInput() }},
		{Cmd: objc.RegisterName("userContentController:didReceiveScriptMessage:"), Fn: func(_ ns, _ objc.SEL, src, msg ns) {
			if src != handler || send(msg, "webView") != mac.web || !objc.Send[bool](send(msg, "frameInfo"), objc.RegisterName("isMainFrame")) || !ownPage() {
				return
			}
			if raw := stringOf(send(msg, "body")); raw != "" {
				a.command(raw)
			}
		}},
		{Cmd: objc.RegisterName("webView:didFinishNavigation:"), Fn: func(_ ns, _ objc.SEL, view, _ ns) {
			if view == mac.web {
				mac.loaded = ownPage()
				if mac.loaded {
					a.engine.Post("{\"k\":\"sync\"}")
				}
			}
		}},
		{Cmd: objc.RegisterName("webView:didStartProvisionalNavigation:"), Fn: func(_ ns, _ objc.SEL, view, _ ns) {
			if view == mac.web && mac.loaded {
				send(view, "stopLoading")
			}
		}},
		{Cmd: objc.RegisterName("webViewWebContentProcessDidTerminate:"), Fn: func(_ ns, _ objc.SEL, view ns) {
			if view == mac.web {
				a.speech.suspend(false)
				mac.loaded = false
				send(view, "loadHTMLString:baseURL:", nsString(page), ns(0))
			}
		}},
		{Cmd: objc.RegisterName("synkoEvents:"), Fn: func(_ ns, _ objc.SEL, _ ns) {
			q.deliverNotices(mac.alerts.post, func() {
				send(app, "activateIgnoringOtherApps:", true)
				send(mac.win, "deminiaturize:", ns(0))
				send(mac.win, "makeKeyAndOrderFront:", ns(0))
			})
			if mac.loaded && ownPage() {
				q.drain(a, func(js string) { send(mac.web, "evaluateJavaScript:completionHandler:", nsString(js), ns(0)) })
			}
		}},
	}
	methods = append(methods, macNotificationMethods(q)...)
	class, err := objc.RegisterClass("SynkoLocalController", objc.GetClass("NSObject"), nil, nil, methods)
	if err != nil {
		return err
	}
	delegate := send(ns(class), "new")
	send(app, "setDelegate:", delegate)
	mac.alerts = newMacAlerts(a, delegate)
	send(handler, "addScriptMessageHandler:name:", delegate, nsString("synko"))
	mac.web = send(send(klass("WKWebView"), "alloc"), "initWithFrame:configuration:", frame, config)
	send(mac.web, "setNavigationDelegate:", delegate)
	mac.win = send(send(klass("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", frame, 15, 2, false)
	send(mac.win, "setDelegate:", delegate)
	if mac.win == 0 || mac.web == 0 {
		return errors.New("não consegui iniciar a janela")
	}
	send(mac.win, "setReleasedWhenClosed:", false)
	send(mac.win, "setTitle:", nsString("Synko"))
	send(mac.win, "setMinSize:", dimensions{Width: 360, Height: 455})
	send(mac.win, "setContentView:", mac.web)
	send(mac.win, "center")
	send(mac.web, "loadHTMLString:baseURL:", nsString(page), ns(0))
	send(klass("NSTimer"), "scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:",
		float64(0.04), delegate, objc.RegisterName("synkoEvents:"), ns(0), true)
	send(mac.win, "makeKeyAndOrderFront:", ns(0))
	send(app, "activateIgnoringOtherApps:", true)
	send(app, "run")
	return nil
}
