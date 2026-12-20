package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

func fastSpeechCPU() bool {
	info, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return false
	}
	seen := false
	for _, line := range strings.Split(string(info), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "flags" {
			continue
		}
		flags := " " + value + " "
		if !strings.Contains(flags, " avx2 ") || !strings.Contains(flags, " fma ") || !strings.Contains(flags, " f16c ") {
			return false
		}
		seen = true
	}
	return seen
}

// GTK 3 + WebKitGTK 4.1. Runtime binding keeps cross builds independent
// of a host sysroot. All widgets and callback handlers use the main thread.
var gui struct {
	win, web                 uintptr
	nativeNew                func(string, uintptr, int32, string, string) uintptr
	run                      func(uintptr) int32
	destroy, unref, listFree func(uintptr)
	free                     func(*byte)
	multiple, local          func(uintptr, int32)
	files                    func(uintptr) uintptr
	length                   func(*byte) uintptr
	listItem                 func(uintptr, uint32) *byte
	filterNew                func() uintptr
	filterName, filterMime   func(uintptr, string)
	addFilter                func(uintptr, uintptr)
	picking                  bool
	atom                     func(string, int32) uintptr
	clipboard                func(uintptr) uintptr
	setText                  func(uintptr, string, int32)
	storeText                func(uintptr)
}

func takeString(p *byte) string {
	if p == nil {
		return ""
	}
	defer gui.free(p)
	n := gui.length(p)
	if n > 3000000 {
		return ""
	}
	return string(unsafe.Slice(p, int(n)))
}
func pick(a *app, c command) {
	if gui.picking {
		return
	}
	gui.picking = true
	defer func() { gui.picking = false }()
	dir := c.Type == "folder"
	action := int32(0)
	title := "Enviar pelo Synko"
	if dir {
		action = 2
		title = "Escolha uma pasta para enviar como ZIP"
	}
	dlg := gui.nativeNew(title, gui.win, action, "Enviar", "Cancelar")
	if dlg == 0 {
		return
	}
	defer gui.unref(dlg)
	defer gui.destroy(dlg)
	gui.local(dlg, 1)
	if !dir {
		gui.multiple(dlg, 1)
		mime := map[string]string{"photos": "image/*", "audio": "audio/*", "video": "video/*", "apk": "application/vnd.android.package-archive"}[c.Type]
		if mime != "" {
			filter := gui.filterNew()
			gui.filterName(filter, "Arquivos compatíveis")
			gui.filterMime(filter, mime)
			gui.addFilter(dlg, filter)
			filter = gui.filterNew()
			gui.filterName(filter, "Todos os arquivos")
			gui.filterMime(filter, "*/*")
			gui.addFilter(dlg, filter)
		}
	}
	if gui.run(dlg) != -3 {
		return
	}
	list := gui.files(dlg)
	if list == 0 {
		return
	}
	defer gui.listFree(list)
	var paths []string
	for i := uint32(0); ; i++ {
		p := gui.listItem(list, i)
		if p == nil {
			break
		}
		name := takeString(p)
		if name != "" {
			paths = append(paths, name)
		}
	}
	a.choose(c.Sid, paths, dir)
}
func copyText(text string) bool {
	board := gui.clipboard(gui.atom("CLIPBOARD", 0))
	if board == 0 {
		return false
	}
	gui.setText(board, text, int32(len(text)))
	gui.storeText(board)
	return true
}
func openLink(a *app, url string) {
	go func() {
		if exec.Command("xdg-open", url).Run() != nil {
			a.toast("Não consegui abrir o link no navegador.")
		}
	}()
}
func reveal(a *app, file string) {
	path := a.docs
	if file != "" {
		path = filepath.Dir(file)
	}
	go func() {
		if exec.Command("xdg-open", path).Run() != nil {
			a.toast("Abra a pasta Synko nos seus downloads.")
		}
	}()
}
func window(a *app, q *queue) error {
	bind := func(so uintptr, name string, f any) { purego.RegisterLibFunc(f, so, name) }
	gtk, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return errors.New("instale o GTK 3 e abra o Synko na sessão gráfica")
	}
	var gtkInit func(uintptr, uintptr) int32
	bind(gtk, "gtk_init_check", &gtkInit)
	if gtkInit(0, 0) == 0 {
		return errors.New("abra o Synko na sessão gráfica do Linux")
	}
	kit, err := purego.Dlopen("libwebkit2gtk-4.1.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return errors.New("instale WebKitGTK 4.1 (libwebkit2gtk-4.1-0)")
	}
	var newWindow func(int32) uintptr
	var title, icon func(uintptr, string)
	var minSize, size func(uintptr, int32, int32)
	var position func(uintptr, int32)
	var add func(uintptr, uintptr)
	var show, unset func(uintptr)
	var present func(uintptr)
	var signal func(uintptr, string, uintptr, uintptr, uintptr, uint32) uint64
	var timer func(uint32, uintptr, uintptr) uint32
	var removeSource func(uint32) int32
	var main, quit func()
	bind(gtk, "gtk_window_new", &newWindow)
	bind(gtk, "gtk_window_set_title", &title)
	bind(gtk, "gtk_window_set_icon_name", &icon)
	bind(gtk, "gtk_window_set_default_size", &size)
	bind(gtk, "gtk_widget_set_size_request", &minSize)
	bind(gtk, "gtk_window_set_position", &position)
	bind(gtk, "gtk_container_add", &add)
	bind(gtk, "gtk_widget_show_all", &show)
	bind(gtk, "gtk_window_present", &present)
	bind(gtk, "gtk_drag_dest_unset", &unset)
	bind(gtk, "g_signal_connect_data", &signal)
	bind(gtk, "g_timeout_add", &timer)
	bind(gtk, "g_source_remove", &removeSource)
	bind(gtk, "gtk_main", &main)
	bind(gtk, "gtk_main_quit", &quit)
	bind(gtk, "gdk_atom_intern", &gui.atom)
	bind(gtk, "gtk_clipboard_get", &gui.clipboard)
	bind(gtk, "gtk_clipboard_set_text", &gui.setText)
	bind(gtk, "gtk_clipboard_store", &gui.storeText)
	bind(gtk, "gtk_file_chooser_native_new", &gui.nativeNew)
	bind(gtk, "gtk_native_dialog_run", &gui.run)
	bind(gtk, "gtk_native_dialog_destroy", &gui.destroy)
	bind(gtk, "gtk_file_chooser_set_local_only", &gui.local)
	bind(gtk, "gtk_file_chooser_set_select_multiple", &gui.multiple)
	bind(gtk, "gtk_file_chooser_get_filenames", &gui.files)
	bind(gtk, "gtk_file_filter_new", &gui.filterNew)
	bind(gtk, "gtk_file_filter_set_name", &gui.filterName)
	bind(gtk, "gtk_file_filter_add_mime_type", &gui.filterMime)
	bind(gtk, "gtk_file_chooser_add_filter", &gui.addFilter)
	bind(gtk, "g_slist_nth_data", &gui.listItem)
	bind(gtk, "g_slist_free", &gui.listFree)
	bind(gtk, "g_object_unref", &gui.unref)
	bind(gtk, "g_free", &gui.free)
	bind(gtk, "strlen", &gui.length)
	var manager func() uintptr
	var register func(uintptr, string) int32
	var webview, jsvalue func(uintptr) uintptr
	var toString func(uintptr) *byte
	var valid func(uintptr) int32
	var ignore func(uintptr)
	var load func(uintptr, string, uintptr)
	var run func(uintptr, string, uintptr, uintptr, uintptr)
	var uri func(uintptr) string
	bind(kit, "webkit_user_content_manager_new", &manager)
	bind(kit, "webkit_user_content_manager_register_script_message_handler", &register)
	bind(kit, "webkit_web_view_new_with_user_content_manager", &webview)
	bind(kit, "webkit_web_view_get_uri", &uri)
	bind(kit, "webkit_web_view_load_html", &load)
	bind(kit, "webkit_web_view_run_javascript", &run)
	bind(kit, "webkit_policy_decision_ignore", &ignore)
	bind(kit, "webkit_javascript_result_get_js_value", &jsvalue)
	bind(kit, "jsc_value_is_string", &valid)
	bind(kit, "jsc_value_to_string", &toString)

	gui.win = newWindow(0)
	title(gui.win, "Synko")
	icon(gui.win, "br.com.synko.Synko")
	size(gui.win, 1120, 740)
	minSize(gui.win, 350, 430)
	position(gui.win, 1)
	m := manager()
	defer gui.unref(m)
	live := true
	signal(m, "script-message-received::synko", purego.NewCallback(func(_ uintptr, result uintptr, _ uintptr) {
		if !live || gui.web == 0 {
			return
		}
		source := uri(gui.web)
		if source != "" && source != "about:blank" {
			return
		}
		val := jsvalue(result)
		if val != 0 && valid(val) != 0 {
			a.command(takeString(toString(val)))
		}
	}), 0, 0, 0)
	if register(m, "synko") == 0 {
		return errors.New("não consegui abrir a interface local")
	}
	gui.web = webview(m)
	var loaded bool
	signal(gui.web, "load-changed", purego.NewCallback(func(_ uintptr, state int32, _ uintptr) {
		if state == 3 {
			loaded = true
		}
	}), 0, 0, 0)
	signal(gui.web, "decide-policy", purego.NewCallback(func(_ uintptr, decision uintptr, kind int32, _ uintptr) int32 {
		if kind == 1 || kind == 0 && loaded {
			ignore(decision)
			return 1
		}
		return 0
	}), 0, 0, 0)
	signal(gui.web, "context-menu", purego.NewCallback(func(_, _, _, _, _ uintptr) int32 { return 1 }), 0, 0, 0)
	unset(gui.web)
	add(gui.win, gui.web)
	signal(gui.win, "unmap", purego.NewCallback(func(_, _ uintptr) {
		a.suspendInput()
	}), 0, 0, 0)
	signal(gui.win, "destroy", purego.NewCallback(func(_, _ uintptr) { live = false; quit() }), 0, 0, 0)
	alerts := newLinuxAlerts(a, q)
	defer alerts.cancel()
	tick := timer(40, purego.NewCallback(func(_ uintptr) int32 {
		if live {
			q.deliverNotices(alerts.post, func() { present(gui.win) })
		}
		if live && loaded {
			q.drain(a, func(js string) { run(gui.web, js, 0, 0, 0) })
		}
		return 1
	}), 0)
	load(gui.web, page, 0)
	show(gui.win)
	main()
	removeSource(tick)
	runtime.KeepAlive(q)
	return nil
}
