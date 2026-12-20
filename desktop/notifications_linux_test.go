package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type testNotification struct {
	app, title, body string
	replaces         uint32
	actions          []string
	hints            map[string]dbus.Variant
}
type testServer struct {
	in     chan testNotification
	closed chan uint32
}

func (s *testServer) GetCapabilities() ([]string, *dbus.Error) {
	return []string{"body", "body-markup", "actions"}, nil
}
func (s *testServer) Notify(app string, replaces uint32, icon, title, body string, actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	s.in <- testNotification{app, title, body, replaces, actions, hints}
	return 42, nil
}
func (s *testServer) CloseNotification(id uint32) *dbus.Error {
	s.closed <- id
	return nil
}

// A real bus, with a test notification service instead of the user's desktop.
// Run only in a new dbus-run-session inside a disposable Linux guest.
func TestLinuxNotifications(t *testing.T) {
	if os.Getenv("SYNKO_TEST_NOTICE_BUS") != "1" {
		t.Skip("needs an isolated D-Bus session")
	}
	srv, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	s := &testServer{make(chan testNotification, 4), make(chan uint32, 4)}
	if err := srv.Export(s, noticePath, noticeBus); err != nil {
		t.Fatal(err)
	}
	if reply, err := srv.RequestName(noticeBus, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal("test session bus is not isolated", reply, err)
	}
	q := &queue{}
	a := &app{notify: q.push}
	l := newLinuxAlerts(a, q)
	defer l.cancel()
	var raised bool
	drain := func() { q.deliverNotices(l.post, func() { raised = true }) }
	read := func() testNotification {
		t.Helper()
		select {
		case m := <-s.in:
			return m
		case <-time.After(15 * time.Second):
			t.Fatal("missing D-Bus delivery")
		}
		return testNotification{}
	}
	slot := strings.Repeat("1", 32)
	q.push(`{"k":"prefs","alerts":true,"previews":true}`)
	a.emit(map[string]string{"k": "arrival", "title": "Celular", "body": "Ação 📷 <b>&", "contact": slot})
	drain()
	first := read()
	if first.app != "Synko" || first.title != "Celular" || first.body != "Ação 📷 &lt;b&gt;&amp;" ||
		first.replaces != 0 || len(first.actions) != 2 || first.actions[0] != "default" ||
		first.hints["category"].Value() != "im.received" {
		t.Fatalf("wrong notification: %+v", first)
	}
	a.emit(map[string]string{"k": "arrival", "title": "Celular", "body": "Arquivo recebido", "contact": slot})
	drain()
	if next := read(); next.replaces != 42 || next.body != "Arquivo recebido" {
		t.Fatal(next)
	}
	if err := srv.Emit(noticePath, noticeBus+".ActionInvoked", uint32(42), "default"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(8 * time.Second); !raised && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
		drain()
	}
	var opened bool
	q.drain(a, func(js string) {
		if strings.Contains(js, "arrival") || strings.Contains(js, "Ação") {
			t.Fatal("private native event reached JS")
		}
		if strings.Contains(js, "notification-open") && strings.Contains(js, slot) {
			opened = true
		}
	})
	if !raised || !opened {
		t.Fatal("notification did not reopen the active contact")
	}
	expectClose := func(reason string) {
		t.Helper()
		select {
		case id := <-s.closed:
			if id != 42 {
				t.Fatal(id)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("previous preview not cleared on " + reason)
		}
	}
	expectClose("activation")
	a.emit(map[string]string{"k": "arrival", "title": "Celular", "body": "Nova mensagem", "contact": slot})
	drain()
	if next := read(); next.replaces != 0 || next.body != "Nova mensagem" {
		t.Fatal("reused a closed banner", next)
	}
	q.push(`{"k":"prefs","alerts":false,"previews":true}`)
	drain()
	expectClose("mute")
	if linuxBody("A & B", false) != "A & B" {
		t.Fatal("plain text changed")
	}
	fmt.Println("SYNKO_NOTIFICATIONS_PASS: D-Bus delivery, markup, update, tap, clear")
}

// Exercise a real Dunst daemon. Its default action operates on the first
// visible notification, so only run this in the dedicated, empty QA guest.
func TestDunstIsolated(t *testing.T) {
	if os.Getenv("SYNKO_DUNST_QA") != "1" {
		t.Skip("needs Dunst on the private QA session bus")
	}
	host, _ := os.Hostname()
	if host != "synkovm" {
		t.Fatal("isolated guest only")
	}
	b, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	svc := b.Object(noticeBus, noticePath)
	const iface = "org.dunstproject.cmd0"
	count := func(expect int) {
		t.Helper()
		var last any
		for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond * 120) {
			n, err := svc.GetProperty(iface + ".displayedLength")
			if err != nil {
				last = err
				continue
			}
			last = n.Value()
			if fmt.Sprint(last) == fmt.Sprint(expect) {
				t.Log("Dunst displayed", last)
				return
			}
		}
		t.Fatalf("expected %d, last displayed status %v", expect, last)
	}
	count(0)
	q := &queue{}
	a := &app{notify: q.push}
	l := newLinuxAlerts(a, q)
	defer l.cancel()
	contact := strings.Repeat("1", 32)
	activated := false
	drain := func() { q.deliverNotices(l.post, func() { activated = true }) }
	q.push(`{"k":"prefs","alerts":true,"previews":false}`)
	emit := func(body string) {
		a.emit(map[string]string{"k": "arrival", "title": "Celular", "body": body, "contact": contact})
		drain()
	}
	emit("Nova mensagem")
	count(1)
	if err := svc.Call(iface+".NotificationAction", 0, uint32(0)).Err; err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); !activated && time.Now().Before(end); {
		time.Sleep(time.Millisecond * 60)
		drain()
	}
	opened := false
	q.drain(a, func(v string) {
		if strings.Contains(v, "notification-open") && strings.Contains(v, contact) {
			opened = true
		}
	})
	if !activated || !opened {
		t.Fatalf("no click callback. raised:%v opened:%v", activated, opened)
	}
	count(0)
	emit("Arquivo recebido")
	count(1)
	q.push(`{"k":"prefs","alerts":false,"previews":false}`)
	drain()
	count(0)
	fmt.Println("SYNKO_DUNST_PASS: text, default action, contact, file and mute")
}
