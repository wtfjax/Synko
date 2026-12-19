package link

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

// The signed-in Windows account decrypts old vaults. Input is accepted
// only once, from the local launcher, before any network interface is used.
type WindowsProfile struct {
	Peer, Token, Pin, IP, Color, Accent, Motion string
	Items                                       []struct {
		Item item
		Path string
	}
}

func CopyWindowsProfiles(root, documents string, key []byte, rows []WindowsProfile) error {
	if len(rows) == 0 {
		return nil
	}
	if _, err := os.Lstat(filepath.Join(root, "Library.dat")); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	v, err := openStore(root, documents, key)
	if err != nil {
		return err
	}
	peers := map[string]bool{}
	for _, p := range rows {
		if len(peers) >= 2 || !valid(p.Token, 64) || !valid(p.Pin, 64) || peers[p.Pin] {
			continue
		}
		peers[p.Pin] = true
		ip, err := netip.ParseAddr(p.IP)
		if err != nil || !private(ip) {
			p.IP = ""
		}
		a := archive{Paired: trust{Name: label(p.Peer), Token: p.Token, Pin: p.Pin, IP: p.IP, Client: true}}
		if len(p.Items) > 150 {
			p.Items = p.Items[len(p.Items)-150:]
		}
		for _, row := range p.Items {
			m := row.Item
			if !valid(m.ID, 32) || m.Size < 0 || m.Size > maxFile || m.Kind != "file" && m.Kind != "text" || units(m.Name) > 5000 {
				continue
			}
			if m.busy() {
				m.Status = "failed"
				m.Rate = 0
			}
			x := entry{Item: m}
			if m.Kind == "file" && m.Status == "done" {
				// Never re-open arbitrary source files from a previous installation.
				if !m.Out && strings.EqualFold(filepath.Dir(row.Path), filepath.Clean(documents)) && safeLeaf(filepath.Base(row.Path)) {
					x.File = filepath.Base(row.Path)
				}
				if v.path(x) == "" {
					x.File = ""
					x.Item.Expired = true
				}
			}
			a.Log = append(a.Log, x)
		}
		if v.Paired.Token == "" {
			v.Paired = a.Paired
			v.Log = a.Log
			if p.Color == "night" {
				v.Color = "night"
			}
			if p.Accent == "silver" || p.Accent == "pearl" || p.Accent == "graphite" {
				v.Accent = p.Accent
			}
			if p.Motion == "off" || p.Motion == "auto" {
				v.Motion = p.Motion
			}
		} else {
			id := random(16)
			if err = v.put("Chat-"+id, a); err != nil {
				return err
			}
			v.Others = append(v.Others, contact{ID: id, Name: a.Paired.Name, IP: a.Paired.IP})
		}
	}
	return v.save()
}
