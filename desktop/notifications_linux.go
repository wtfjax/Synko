package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	noticeBus  = "org.freedesktop.Notifications"
	noticePath = dbus.ObjectPath("/org/freedesktop/Notifications")
)

// A private connection to the user's session bus. No message is ever passed
// to a shell, another process's command line, a file, or a network service.
type linuxAlerts struct {
	cancel  context.CancelFunc
	mu      sync.Mutex
	pending []nativeNotice
	wake    chan struct{}
}

func newLinuxAlerts(a *app, q *queue) *linuxAlerts {
	ctx, cancel := context.WithCancel(context.Background())
	l := &linuxAlerts{cancel: cancel, wake: make(chan struct{}, 1)}
	go l.run(ctx, a, q)
	return l
}

func (l *linuxAlerts) post(n nativeNotice) {
	if n.K == "prefs" && !n.Clear {
		return
	}
	l.mu.Lock()
	if n.Clear {
		l.pending = nil
	}
	if len(l.pending) >= 32 {
		l.pending = l.pending[:1]
	}
	l.pending = append(l.pending, n)
	select {
	case l.wake <- struct{}{}:
	default:
	}
	l.mu.Unlock()
}

// The body may be interpreted as markup. Use plain Unicode for servers
// without that capability and escape markup for servers that implement it.
func linuxBody(s string, markup bool) string {
	if !markup {
		return s
	}
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func (l *linuxAlerts) run(ctx context.Context, a *app, q *queue) {
	var bus *dbus.Conn
	var actions, markup, blocked bool
	var signals chan *dbus.Signal
	shown := make(map[uint32]string)
	reset := func() {
		if bus != nil {
			_ = bus.Close()
		}
		bus, signals = nil, nil
		actions, markup = false, false
		clear(shown)
	}
	defer reset()
	connect := func() error {
		var err error
		bus, err = dbus.ConnectSessionBus(dbus.WithContext(ctx))
		if err != nil {
			return err
		}
		call, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		var caps []string
		srv := bus.Object(noticeBus, noticePath)
		if err := srv.CallWithContext(call, noticeBus+".GetCapabilities", 0).Store(&caps); err != nil {
			return err
		}
		for _, c := range caps {
			switch c {
			case "actions":
				actions = true
			case "body-markup":
				markup = true
			}
		}
		signals = make(chan *dbus.Signal, 32)
		bus.Signal(signals)
		if err := bus.AddMatchSignalContext(call, dbus.WithMatchSender(noticeBus),
			dbus.WithMatchObjectPath(noticePath), dbus.WithMatchInterface(noticeBus)); err != nil {
			actions = false
		}
		return nil
	}
	// Some servers (including Dunst's default action) leave a banner up
	// after activation. Retire our ID before sending another message.
	dismiss := func(id uint32) {
		delete(shown, id)
		bus.Object(noticeBus, noticePath).Call(noticeBus+".CloseNotification", dbus.FlagNoReplyExpected, id)
	}
	show := func(n nativeNotice) error {
		if n.Clear {
			for id := range shown {
				dismiss(id)
			}
			return nil
		}
		if bus == nil {
			if err := connect(); err != nil {
				return err
			}
		}
		var replaceID uint32
		for id, contact := range shown {
			if contact == n.Contact {
				replaceID = id
				break
			}
		}
		buttons := []string{}
		if actions {
			buttons = []string{"default", "Abrir o Synko"}
		}
		hints := map[string]dbus.Variant{
			"category":      dbus.MakeVariant("im.received"),
			"desktop-entry": dbus.MakeVariant("br.com.synko.Synko"),
			"urgency":       dbus.MakeVariant(byte(1)),
		}
		call, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		var id uint32
		err := bus.Object(noticeBus, noticePath).CallWithContext(call, noticeBus+".Notify", 0,
			"Synko", replaceID, "br.com.synko.Synko", n.Title, linuxBody(n.Body, markup), buttons, hints, int32(-1)).Store(&id)
		if err == nil {
			delete(shown, replaceID)
			shown[id] = n.Contact
		}
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return
		case s, ok := <-signals:
			if !ok {
				reset()
				continue
			}
			if s == nil || s.Path != noticePath || len(s.Body) < 2 {
				continue
			}
			id, _ := s.Body[0].(uint32)
			if contact, found := shown[id]; found {
				switch s.Name {
				case noticeBus + ".ActionInvoked":
					if s.Body[1] == "default" {
						q.activate(contact)
						dismiss(id)
					}
				case noticeBus + ".NotificationClosed":
					delete(shown, id)
				}
			}
		case <-l.wake:
			l.mu.Lock()
			if len(l.pending) == 0 {
				l.mu.Unlock()
				continue
			}
			n := l.pending[0]
			l.pending = l.pending[1:]
			if len(l.pending) != 0 {
				select {
				case l.wake <- struct{}{}:
				default:
				}
			}
			l.mu.Unlock()
			err := show(n)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				reset()
				if n.Test {
					a.toast("Confira o serviço de notificações do Linux.")
				} else {
					a.toast(n.Title + " · " + n.Body)
				}
			}
			if !n.Clear && blocked != (err != nil) {
				blocked = err != nil
				a.emit(map[string]any{"k": "notification-status", "blocked": blocked})
			}
		}
	}
}
