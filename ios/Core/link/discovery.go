package link

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const discoveryPort = 47683

// The optional LAN beacon is never used as proof of identity. Discovery
// only supplies names and IPs; pins, tokens and paths stay out of the UI.
func (e *Engine) beacon(source netip.Addr, question string) string {
	if !strings.HasPrefix(question, "SYNKO?1:") || !valid(question[8:], 32) {
		return ""
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.platform == "iPhone" || !e.running || !e.enabled || e.active != nil || e.listeners[e.route(source)] == nil {
		return ""
	}
	return "SYNKO!1:" + question[8:] + ":" + e.pin + ":" + base64.StdEncoding.EncodeToString([]byte(e.name))
}
func (e *Engine) Advertise(ctx context.Context) {
	if e.platform == "iPhone" {
		return
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: discoveryPort})
	if err != nil {
		return
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	var buf [128]byte
	var then int64
	var count int
	for {
		n, a, err := c.ReadFromUDPAddrPort(buf[:])
		if err != nil {
			return
		}
		if n != 40 {
			continue
		}
		now := time.Now().Unix()
		if now != then {
			then = now
			count = 0
		}
		if count >= 10 {
			continue
		}
		response := e.beacon(a.Addr().Unmap(), string(buf[:n]))
		if response == "" {
			continue
		}
		count++
		c.WriteToUDPAddrPort([]byte(response), a)
	}
}

func broadcast(n netip.Prefix) netip.Addr {
	if !private(n.Addr()) || n.Bits() < 1 || n.Bits() > 30 {
		return netip.Addr{}
	}
	b := n.Addr().As4()
	binary.BigEndian.PutUint32(b[:], binary.BigEndian.Uint32(b[:])|(^uint32(0)>>n.Bits()))
	a := netip.AddrFrom4(b)
	if !private(a) {
		return netip.Addr{}
	}
	return a
}
func nearbyName(response, nonce string) string {
	parts := strings.Split(response, ":")
	if len(parts) != 4 || parts[0] != "SYNKO!1" || parts[1] != nonce || !valid(parts[2], 64) || len(parts[3]) > 256 {
		return ""
	}
	b, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil || !utf8.Valid(b) || len(b) == 0 || units(string(b)) > 48 {
		return ""
	}
	return label(string(b))
}
func (e *Engine) search(slot string, networks []netip.Prefix) {
	nonce := random(16)
	var lock sync.Mutex
	var wg sync.WaitGroup
	list := make([]object, 0)
	seen := map[netip.Addr]bool{}
	for _, n := range networks {
		seen[n.Addr()] = true
	}
	for _, n := range networks[:min(12, len(networks))] {
		to := broadcast(n)
		if !to.IsValid() {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: n.Addr().AsSlice()})
			if err != nil {
				return
			}
			defer udp.Close()
			until := time.Now().Add(1500 * time.Millisecond)
			udp.SetDeadline(until)
			if _, err = udp.WriteToUDPAddrPort([]byte("SYNKO?1:"+nonce), netip.AddrPortFrom(to, discoveryPort)); err != nil {
				return
			}
			var b [512]byte
			for time.Now().Before(until) {
				k, src, err := udp.ReadFromUDPAddrPort(b[:])
				if err != nil {
					return
				}
				ip := src.Addr().Unmap()
				if src.Port() != discoveryPort || !matches(n, ip) {
					continue
				}
				name := nearbyName(string(b[:k]), nonce)
				if name == "" {
					continue
				}
				lock.Lock()
				if !seen[ip] && len(list) < 32 {
					list = append(list, object{"ip": ip.String(), "name": name})
					seen[ip] = true
				}
				lock.Unlock()
			}
		}()
	}
	wg.Wait()
	e.mu.Lock()
	defer e.mu.Unlock()
	e.searching = false
	if e.Slot == slot && e.running {
		if !slices.Equal(e.networks, networks) {
			list = nil
		}
		e.emit(object{"k": "nearby", "items": list})
	}
}
