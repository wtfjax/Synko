package link

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// Engine has one active connection. All changes visible to the UI and disk
// are serialized by mu. Socket I/O is never done with that lock held.
type Engine struct {
	*store
	name, platform   string
	mu               sync.Mutex
	notify           func(string)
	running, enabled bool
	searching        bool
	networks         []netip.Prefix
	listeners        map[netip.Addr]net.Listener
	active           *session
	failure          string
	retry, saveTimer *time.Timer
	allowAfter       time.Time
}

type command struct {
	K, IP, ID, Code, Text, Key, Value, Sid, Type, Data, Format string
	Seconds                                                    int
	source                                                     *source
}
type session struct {
	engine        *Engine
	ctx           context.Context
	cancel        context.CancelFunc
	token         string // opaque local session ID, independent of the credential
	client        bool
	local, remote string
	conn          *tls.Conn
	wireDirect    bool
	answer        chan bool
	commands      chan command
	// Guarded by engine.mu
	name, code     string
	online, direct bool
}

func New(root, documents string, key []byte, notify func(string)) (*Engine, error) {
	return NewDevice(root, documents, key, "iPhone", notify)
}

// A device, whether handheld or desktop, can initiate or accept the first
// connection. The selected conversation determines the role on reconnect.
func NewDevice(root, documents string, key []byte, platform string, notify func(string)) (*Engine, error) {
	switch platform {
	case "iPhone", "Windows", "Mac", "Linux":
	default:
		return nil, badPacket
	}
	v, err := openStore(root, documents, key)
	if err != nil {
		return nil, err
	}
	name := platform
	if platform != "iPhone" {
		name += " " + strings.ToUpper(v.pin[:4])
	}
	return &Engine{store: v, name: name, platform: platform, notify: notify, enabled: true, listeners: make(map[netip.Addr]net.Listener)}, nil
}
func (e *Engine) emit(o object) {
	if e.notify == nil {
		return
	}
	data, err := json.Marshal(o)
	if err == nil {
		e.notify(string(data))
	}
}
func (e *Engine) toast(t string) { e.emit(object{"k": "toast", "text": t}) }
func (e *Engine) state() {
	addr := make([]string, 0, len(e.networks))
	for _, n := range e.networks {
		if e.listeners[n.Addr()] != nil || e.Paired.Client {
			addr = append(addr, n.Addr().String())
		}
	}
	status, peer, ip, code, mode, sid := "idle", e.Paired.Name, e.Paired.IP, "", "Wi-Fi local", ""
	client := e.Paired.Client
	if !e.enabled {
		status = "off"
	} else if !e.running {
		status = "starting"
	} else if c := e.active; c != nil {
		status = "connecting"
		ip = c.remote
		client = c.client
		if c.name != "" {
			peer = c.name
		}
		if c.online {
			status = "online"
			sid = c.token
		} else if c.code != "" {
			status = "pair"
			code = c.code
		}
		if c.direct {
			mode = "Wi-Fi Direct"
		}
	}
	e.emit(object{"k": "state", "state": status, "known": e.Paired.Token != "", "self": e.name, "platform": e.platform, "peer": peer, "ip": ip,
		"contact": e.Slot, "contacts": e.contacts(),
		"addr": strings.Join(addr, " · "), "code": code, "mode": mode, "error": e.failure, "client": client, "sid": sid})
}
func private(a netip.Addr) bool { return a.Is4() && (a.IsPrivate() || a.IsLinkLocalUnicast()) }
func matches(n netip.Prefix, a netip.Addr) bool {
	if !private(a) || !n.Contains(a) || n.Addr() == a || n.Bits() < 1 || n.Bits() > 30 {
		return false
	}
	b := a.As4()
	val := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	hostMask := ^uint32(0) >> n.Bits()
	return val&hostMask != 0 && val&hostMask != hostMask
}
func (e *Engine) route(a netip.Addr) netip.Addr {
	var local netip.Addr
	bits := 0
	for _, n := range e.networks {
		if n.Addr() == a {
			return netip.Addr{}
		}
		if n.Bits() > bits && matches(n, a) {
			local = n.Addr()
			bits = n.Bits()
		}
	}
	return local
}

// Only the native host supplies interfaces obtained from getifaddrs.
// There is no Internet fallback, broadcast scanning, or wildcard listener.
func (e *Engine) SetNetwork(foreground bool, cidrs string) {
	networks := []netip.Prefix{}
	if foreground {
		for _, s := range strings.Fields(cidrs) {
			n, err := netip.ParsePrefix(s)
			if err == nil && private(n.Addr()) && n.Bits() > 0 && n.Bits() <= 30 && !slices.Contains(networks, n) {
				networks = append(networks, n)
			}
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running == foreground && slices.Equal(e.networks, networks) {
		return
	}
	e.running = foreground
	e.networks = networks
	e.failure = ""
	if c := e.active; c != nil {
		addr, err := netip.ParseAddr(c.remote)
		if !foreground || err != nil || e.route(addr).String() != c.local {
			e.drop()
			if foreground {
				e.failure = "A rede mudou. Confira a conexão antes de reenviar itens interrompidos."
			}
		}
	}
	e.resetListeners()
	if !foreground {
		e.cancelRetry()
		if e.saveTimer != nil {
			e.saveTimer.Stop()
			e.saveTimer = nil
		}
		if e.save() != nil {
			e.failure = "Não consegui guardar a conversa. Confira o espaço disponível."
		}
	} else {
		e.schedule(400 * time.Millisecond)
	}
	e.state()
}
func (e *Engine) resetListeners() {
	for k, l := range e.listeners {
		l.Close()
		delete(e.listeners, k)
	}
	if !e.running || !e.enabled || e.Paired.Client {
		return
	}
	for _, n := range e.networks {
		local := n.Addr()
		ln, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(local, port)))
		if err != nil {
			continue
		}
		e.listeners[local] = ln
		go e.accept(ln, n)
	}
	if len(e.networks) > 0 && len(e.listeners) == 0 {
		e.failure = "Não consegui receber conexões. Confira a permissão de rede local e se o Synko já está aberto."
	}
}
func (e *Engine) accept(l net.Listener, n netip.Prefix) {
	for {
		raw, err := l.Accept()
		if err != nil {
			return
		}
		a := raw.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
		e.mu.Lock()
		if e.listeners[n.Addr()] != l || !e.enabled || !e.running || e.active != nil || e.Paired.Client || e.route(a) != n.Addr() ||
			time.Now().Before(e.allowAfter) || !matches(n, a) {
			e.mu.Unlock()
			raw.Close()
			continue
		}
		e.start(raw, n.Addr().String(), a.String())
		e.mu.Unlock()
	}
}
func (e *Engine) cancelRetry() {
	if e.retry != nil {
		e.retry.Stop()
		e.retry = nil
	}
}
func (e *Engine) schedule(delay time.Duration) {
	e.cancelRetry()
	if !e.Paired.Client || !e.enabled || !e.running || e.active != nil || len(e.networks) == 0 {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if timer != e.retry {
			return
		}
		e.retry = nil
		if e.enabled && e.running && e.Paired.Client && e.active == nil {
			e.connect(e.Paired.IP)
		}
	})
	e.retry = timer
}
func (e *Engine) connect(ip string) {
	if !e.running || e.active != nil {
		return
	}
	if e.Paired.Token != "" && !e.Paired.Client {
		e.toast("O vínculo atual recebe conexão do outro aparelho.")
		return
	}
	a, err := netip.ParseAddr(ip)
	local := e.route(a)
	if err != nil || !local.IsValid() {
		e.failure = "Confira o endereço do outro aparelho. Os dois precisam estar na mesma rede Wi-Fi."
		e.state()
		return
	}
	e.enabled = true
	e.start(nil, local.String(), ip)
}
func (e *Engine) start(raw net.Conn, local, remote string) {
	e.cancelRetry()
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{engine: e, ctx: ctx, cancel: cancel, token: random(16), client: raw == nil,
		local: local, remote: remote, commands: make(chan command, 96), answer: make(chan bool, 1)}
	e.active = s
	e.failure = ""
	e.state()
	go s.run(raw, e.Paired)
}
func (e *Engine) drop() {
	if c := e.active; c != nil {
		e.active = nil
		c.cancel()
		e.failPending()
		e.saveLater()
	}
}
func (s *session) prompt(peer, code string) bool {
	e := s.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active != s || !e.running || !e.enabled {
		return false
	}
	s.name, s.code = peer, code
	e.state()
	return true
}
func (s *session) waitApproval() bool {
	// During human confirmation the peer must wait for our next message.
	// Detect a refusal or a network loss immediately, even on the client.
	read := make(chan bool, 1)
	go func() {
		var b [1]byte
		n, err := s.conn.Read(b[:])
		var timeout net.Error
		read <- n == 0 && errors.As(err, &timeout) && timeout.Timeout()
	}()
	select {
	case answer := <-s.answer:
		if !answer || s.conn.SetReadDeadline(time.Now()) != nil || !<-read {
			return false
		}
		return s.conn.SetReadDeadline(time.Now().Add(90*time.Second)) == nil
	case <-read:
		return false
	case <-s.ctx.Done():
		return false
	case <-time.After(88 * time.Second):
		return false
	}
}
func (s *session) remember(peer trust) bool {
	e := s.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active != s || !e.running || !e.enabled {
		return false
	}
	previous := e.Paired
	e.Paired = peer
	if e.save() != nil {
		e.Paired = previous
		return false
	}
	if peer.Client && !previous.Client {
		e.resetListeners()
	}
	s.name = peer.Name
	return true
}
func (s *session) run(raw net.Conn, old trust) {
	err := s.exchange(raw, old)
	s.cancel()
	e := s.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	// No command can be added once the session becomes inactive.
	for len(s.commands) > 0 {
		if c := <-s.commands; c.source != nil {
			c.source.dispose()
		}
	}
	if e.active != s {
		return
	}
	e.drop()
	switch {
	case s.online:
		e.failure = "A conexão caiu. Mantenha o Synko aberto nos dois aparelhos."
	case errors.Is(err, occupied):
		e.failure = "Já existe um vínculo diferente. Confira os aparelhos antes de trocar o vínculo."
	case errors.Is(err, identityChanged):
		e.failure = "A identidade do aparelho mudou. Confira o IP e o vínculo."
	case errors.Is(err, saveError):
		e.failure = "Não consegui salvar o vínculo neste aparelho."
	case s.code != "" || errors.Is(err, notConfirmed):
		e.failure = "Conexão não confirmada. Confira o código nos dois aparelhos."
	case s.client:
		e.failure = "Sem resposta. Confira o IP, a rede Wi-Fi e a permissão de Rede Local do Synko."
	default:
		e.failure = "A tentativa de conexão foi interrompida."
	}
	if !s.client && !s.online {
		e.allowAfter = time.Now().Add(time.Second)
	}
	if !errors.Is(err, identityChanged) && !errors.Is(err, occupied) {
		e.schedule(8 * time.Second)
	}
	e.state()
}
func (s *session) exchange(raw net.Conn, old trust) error {
	var err error
	if s.client && raw == nil {
		d := net.Dialer{Timeout: 6 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(s.local)}}
		raw, err = d.DialContext(s.ctx, "tcp4", fmt.Sprintf("%s:%d", s.remote, port))
		if err != nil {
			return err
		}
	}
	defer raw.Close()
	stop := context.AfterFunc(s.ctx, func() { raw.Close() })
	defer stop()
	raw.SetDeadline(time.Now().Add(12 * time.Second))
	if s.client {
		s.conn = tls.Client(raw, clientTLS(old.Pin))
	} else {
		cfg := tlsConfig()
		cfg.Certificates = []tls.Certificate{s.engine.cert}
		s.conn = tls.Server(raw, cfg)
	}
	if err = s.conn.HandshakeContext(s.ctx); err != nil {
		return err
	}
	if s.client {
		err = s.clientPair(old)
	} else {
		err = s.serverPair(old)
	}
	if err != nil {
		return err
	}
	s.conn.SetDeadline(time.Time{})
	e := s.engine
	e.mu.Lock()
	if e.active != s || !e.running || !e.enabled {
		e.mu.Unlock()
		return notConfirmed
	}
	s.online = true
	s.direct = s.wireDirect
	s.code = ""
	e.state()
	e.mu.Unlock()
	return s.transfer()
}
func (e *Engine) Post(raw string) {
	if len(raw) > 2801000 {
		return
	}
	var c command
	if json.Unmarshal([]byte(raw), &c) != nil || len(c.K) > 24 || len(raw) > 36000 && c.K != "capture" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.active
	switch c.K {
	case "sync":
		e.sync()
	case "notification-test":
		if !e.Muted {
			e.emit(object{"k": "arrival", "test": true, "title": "Synko", "body": "Tudo certo! Os avisos deste aparelho estão funcionando."})
		}
	case "scan":
		if e.running && e.platform != "iPhone" && !e.searching {
			e.searching = true
			go e.search(e.Slot, slices.Clone(e.networks))
		}
	case "switch":
		if c.Key != e.Slot {
			e.sync()
			return
		}
		e.switchContact(c.ID)
	case "pref":
		switch {
		case c.Key == "color" && (c.Value == "light" || c.Value == "night"):
			e.Color = c.Value
		case c.Key == "accent" && (c.Value == "pearl" || c.Value == "silver" || c.Value == "graphite"):
			e.Accent = c.Value
		case c.Key == "motion" && (c.Value == "off" || c.Value == "auto"):
			e.Motion = c.Value
		case (c.Key == "alerts" || c.Key == "previews") && (c.Value == "on" || c.Value == "off"):
			muted, previews := e.Muted, e.Previews
			if c.Key == "alerts" {
				e.Muted = c.Value == "off"
			} else {
				e.Previews = c.Value == "on"
			}
			if e.save() != nil {
				e.Muted, e.Previews = muted, previews
				e.toast("Não consegui salvar os ajustes de notificação.")
			}
			e.prefs()
			return
		default:
			return
		}
		e.saveLater()
	case "disconnect", "forget":
		e.drop()
		e.cancelRetry()
		e.enabled = false
		e.failure = ""
		if c.K == "forget" && e.clear(true) != nil {
			e.failure = "Não consegui remover o vínculo. A conversa foi mantida. Confira o espaço disponível e tente novamente."
			e.toast(e.failure)
		}
		e.resetListeners()
		e.sync()
	case "erase":
		if e.clear(false) != nil {
			e.toast("A conversa foi mantida. Confira o espaço disponível e tente novamente.")
		}
		e.sync()
	case "wake":
		e.enabled = true
		e.failure = ""
		e.resetListeners()
		e.schedule(10 * time.Millisecond)
		e.state()
	case "connect":
		e.connect(c.IP)
	case "approve", "reject":
		if s == nil || s.online || s.code == "" || s.code != c.Code || !e.running {
			return
		}
		if c.K == "reject" {
			e.drop()
			e.allowAfter = time.Now().Add(time.Second)
			e.state()
			return
		}
		select {
		case s.answer <- true:
		default:
		}
	case "voice":
		go e.voice(c.ID)
	case "sample", "capture", "text", "pause", "resume", "cancel":
		if s == nil || !s.online || s.token != c.Sid || !e.running {
			if c.K == "capture" {
				e.emit(object{"k": "captured", "ok": false})
			}
			e.toast("A conexão mudou. Confira o aparelho antes de enviar.")
			return
		}
		if c.K == "capture" || c.K == "sample" {
			go e.captured(s, c)
			return
		}
		select {
		case s.commands <- c:
		default:
			e.toast("A fila está cheia. Aguarde um instante.")
		}
	}
}
