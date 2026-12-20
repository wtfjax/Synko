package main

import (
	"structs"
	"sync/atomic"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// UserNotifications constants shared by macOS 13+ and iOS 17.4+.
const (
	authorizationSound = 1 << 1
	authorizationAlert = 1 << 2
	presentSound       = 1 << 1
	presentList        = 1 << 3
	presentBanner      = 1 << 4
)

type macAlerts struct {
	a                 *app
	center            ns
	enabled           bool // main thread
	checking, blocked atomic.Bool
}

// Apple's native completion blocks are not Go-created objc.NewBlock values.
// Call their invoke pointer synchronously using the public Clang blocks ABI.
// https://clang.llvm.org/docs/Block-ABI-Apple.html#high-level
type completionBlock struct {
	_               structs.HostLayout
	isa             uintptr
	flags, reserved uint32
	invoke          uintptr
}

func macNotificationMethods(q *queue) []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: objc.RegisterName("applicationDidBecomeActive:"), Fn: func(_ ns, _ objc.SEL, _ ns) {
			if mac.alerts != nil && mac.alerts.enabled {
				mac.alerts.permission()
			}
		}},
		{Cmd: objc.RegisterName("userNotificationCenter:willPresentNotification:withCompletionHandler:"),
			Fn: func(_ ns, _ objc.SEL, _, _ ns, done *completionBlock) {
				if done != nil && done.invoke != 0 {
					var finish func(*completionBlock, uintptr)
					purego.RegisterFunc(&finish, done.invoke)
					finish(done, presentSound|presentList|presentBanner)
				}
			}},
		{Cmd: objc.RegisterName("userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:"),
			Fn: func(_ ns, _ objc.SEL, _, response ns, done *completionBlock) {
				request := send(send(response, "notification"), "request")
				contact := stringOf(send(request, "identifier"))
				if len(contact) != 32 {
					contact = ""
				}
				q.activate(contact)
				if done != nil && done.invoke != 0 {
					var finish func(*completionBlock)
					purego.RegisterFunc(&finish, done.invoke)
					finish(done)
				}
			}},
	}
}

func newMacAlerts(a *app, delegate ns) *macAlerts {
	m := &macAlerts{a: a}
	// A bare command-line build has no bundle to authorize. Opening the
	// desktop must still work when the native center is unavailable.
	if stringOf(send(send(klass("NSBundle"), "mainBundle"), "bundleIdentifier")) == "" {
		return m
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/UserNotifications.framework/UserNotifications",
		purego.RTLD_GLOBAL|purego.RTLD_LAZY); err == nil {
		m.center = send(klass("UNUserNotificationCenter"), "currentNotificationCenter")
		if m.center != 0 {
			send(m.center, "setDelegate:", delegate)
		}
	}
	return m
}

func (m *macAlerts) permission() {
	if !m.checking.CompareAndSwap(false, true) {
		return
	}
	status := func(blocked bool) {
		m.blocked.Store(blocked)
		m.checking.Store(false)
		m.a.emit(map[string]any{"k": "notification-status", "blocked": blocked})
	}
	if m.center == 0 {
		status(true)
		return
	}
	// The system remembers the user's choice. Subsequent checks do not
	// prompt again and reflect a change made in System Settings.
	result := objc.NewBlock(func(_ objc.Block, granted bool, err ns) {
		status(!granted || err != 0)
	})
	defer result.Release()
	send(m.center, "requestAuthorizationWithOptions:completionHandler:",
		uintptr(authorizationAlert|authorizationSound), result)
}

func (m *macAlerts) post(n nativeNotice) {
	if n.K == "prefs" {
		m.enabled = n.Alerts
		if n.Clear && m.center != 0 {
			send(m.center, "removeAllPendingNotificationRequests")
			send(m.center, "removeAllDeliveredNotifications")
		}
		if m.enabled {
			m.permission()
		}
		return
	}
	if m.center == 0 || m.blocked.Load() {
		if n.Test {
			m.a.toast("Permita as notificações do Synko nos Ajustes do Sistema.")
			m.permission()
		} else if m.center == 0 {
			m.a.toast(n.Title + " · " + n.Body)
		}
		return
	}
	key := n.Contact
	if n.Test {
		key = "synko-test"
	} else if len(key) != 32 {
		return
	}
	content := send(klass("UNMutableNotificationContent"), "new")
	defer send(content, "release")
	send(content, "setTitle:", nsString(n.Title))
	send(content, "setBody:", nsString(n.Body))
	send(content, "setSound:", send(klass("UNNotificationSound"), "defaultSound"))
	send(content, "setThreadIdentifier:", nsString(key))
	request := send(klass("UNNotificationRequest"), "requestWithIdentifier:content:trigger:", nsString(key), content, ns(0))
	callback := objc.NewBlock(func(_ objc.Block, err ns) {
		if err != 0 && n.Test {
			m.a.toast("Confira os avisos do Synko em Ajustes do Sistema → Notificações.")
		}
	})
	defer callback.Release()
	send(m.center, "addNotificationRequest:withCompletionHandler:", request, callback)
}
