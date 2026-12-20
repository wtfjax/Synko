package link

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type trust struct {
	Name, Token string
	Client      bool
	IP, Pin     string
}

type item struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Out     bool   `json:"out"`
	At      int64  `json:"at"`
	Status  string `json:"s"`
	Size    int64  `json:"size"`
	Loaded  int64  `json:"loaded"`
	Rate    int64  `json:"rate"`
	SHA     string `json:"sha,omitempty"`
	Saved   string `json:"saved,omitempty"`
	Expired bool   `json:"expired,omitempty"`
}

func (m item) busy() bool {
	switch m.Status {
	case "queued", "waiting", "running", "paused":
		return true
	}
	return false
}

type entry struct {
	Item item
	// Only a single filename, relative to the current sandbox. The container
	// changes on iOS updates. No absolute path is ever restored from disk.
	File      string
	Temporary bool
}
type library struct {
	Paired                trust
	Slot                  string
	Others                []contact
	Color, Accent, Motion string
	Muted, Previews       bool
	Log                   []entry
}
type store struct {
	root, documents, staging, sent string
	seal                           cipher.AEAD
	cert                           tls.Certificate
	pin                            string
	library
}

// The 32-byte application key comes from the device-only iOS Keychain.
// Different authenticated names keep the identity and the history separate.
func openStore(root, documents string, key []byte) (*store, error) {
	if len(key) != 32 || !filepath.IsAbs(root) || !filepath.IsAbs(documents) || filepath.Clean(root) == filepath.Clean(documents) {
		return nil, badPacket
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	box, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	v := &store{root: root, documents: documents, staging: filepath.Join(root, "Staging"), sent: filepath.Join(root, "Sent"), seal: box}
	for _, p := range []string{root, documents, v.staging, v.sent} {
		if err = os.MkdirAll(p, 0700); err != nil {
			return nil, err
		}
	}
	var id identity
	if err = v.read("Identity", &id); errors.Is(err, os.ErrNotExist) {
		if id, err = newIdentity(); err == nil {
			err = v.put("Identity", id)
		}
	}
	if err != nil {
		return nil, err
	}
	if v.cert, err = id.certificate(); err != nil {
		return nil, err
	}
	v.pin = digest(id.DER)
	v.Color, v.Accent, v.Motion = "light", "silver", "auto"
	if err = v.read("Library", &v.library); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	t := v.Paired
	if (t != trust{} && (!valid(t.Token, 64) || t.Name == "")) || (t.Client && !valid(t.Pin, 64)) || len(v.Log) > 150 {
		return nil, badPacket
	}
	keep := map[string]bool{}
	if err := v.checkContacts(keep); err != nil {
		return nil, err
	}
	for i := range v.Log {
		x := &v.Log[i]
		if !valid(x.Item.ID, 32) || x.File != "" && !safeLeaf(x.File) {
			return nil, badPacket
		}
		if x.Item.busy() {
			x.Item.Status = "failed"
			x.Item.Rate = 0
		}
		if x.Temporary && x.File != "" && x.Item.Status == "done" {
			keep[x.Item.ID] = true
		}
	}
	// Nothing outside the application's own staging area is garbage collected.
	for _, dir := range []string{v.staging, v.sent} {
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if dir == v.staging && strings.HasPrefix(f.Name(), "part-") && !f.IsDir() {
				_ = os.Remove(filepath.Join(dir, f.Name()))
			}
			if dir == v.sent && valid(f.Name(), 32) && !keep[f.Name()] && f.IsDir() {
				_ = os.RemoveAll(filepath.Join(dir, f.Name()))
			}
		}
	}
	return v, nil
}
func (v *store) read(key string, dst any) error {
	f, err := os.Open(filepath.Join(v.root, key+".dat"))
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16<<20))
	if err != nil {
		return err
	}
	n := v.seal.NonceSize()
	if len(b) < n+v.seal.Overhead() {
		return badPacket
	}
	data, err := v.seal.Open(nil, b[:n], b[n:], []byte("Synko iOS 1 "+key))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
func (v *store) put(key string, src any) error {
	raw, err := json.Marshal(src)
	if err != nil {
		return err
	}
	iv := make([]byte, v.seal.NonceSize())
	rand.Read(iv)
	b := v.seal.Seal(iv, iv, raw, []byte("Synko iOS 1 "+key))
	if len(b) > 16<<20 {
		return badPacket
	}
	f, err := os.CreateTemp(v.staging, "part-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(v.root, key+".dat"))
}
func (v *store) save() error { return v.put("Library", v.library) }
func (v *store) find(id string) *entry {
	for i := range v.Log {
		if v.Log[i].Item.ID == id {
			return &v.Log[i]
		}
	}
	return nil
}
func (v *store) removeCopy(x entry) {
	if x.Temporary && valid(x.Item.ID, 32) {
		_ = os.RemoveAll(filepath.Join(v.sent, x.Item.ID))
	}
}

// Commit the new index before evicting any private copy. If the volume is
// full, the on-screen conversation and the persisted link must still agree.
func (v *store) clear(forget bool) error {
	next := v.library
	next.Log = make([]entry, 0, len(v.Log))
	if forget {
		next.Paired = trust{}
		next.Slot = random(16)
	} else {
		for _, x := range v.Log {
			if x.Item.busy() {
				next.Log = append(next.Log, x)
			}
		}
	}
	if err := v.put("Library", next); err != nil {
		return err
	}
	previous := v.Log
	v.library = next
	for _, x := range previous {
		if forget || !x.Item.busy() {
			v.removeCopy(x)
		}
	}
	return nil
}
func (v *store) path(x entry) string {
	if x.Item.Status != "done" || x.Item.Kind != "file" || !safeLeaf(x.File) || !valid(x.Item.ID, 32) {
		return ""
	}
	p := filepath.Join(v.documents, x.File)
	if x.Temporary {
		p = filepath.Join(v.sent, x.Item.ID, x.File)
	}
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() || info.Size() != x.Item.Size {
		return ""
	}
	return p
}
func (e *Engine) Location(id string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if x := e.find(id); x != nil {
		return e.path(*x)
	}
	return ""
}
func (e *Engine) saveLater() {
	if e.saveTimer != nil {
		return
	}
	e.saveTimer = time.AfterFunc(350*time.Millisecond, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.saveTimer = nil
		if e.save() != nil {
			e.toast("Não consegui salvar a conversa. Confira o espaço livre.")
		}
	})
}
func (e *Engine) record(x entry) {
	m := x.Item
	old := e.find(m.ID)
	// Only the transition into a completed inbound item is an arrival.
	// History, reconnection, progress and acknowledgements never trigger it.
	arrived := !m.Out && m.Status == "done" && (old == nil || old.Item.busy())
	if old != nil {
		*old = x
	} else {
		e.Log = append(e.Log, x)
	}
	for len(e.Log) > 150 {
		pos := slices.IndexFunc(e.Log, func(row entry) bool { return !row.Item.busy() })
		if pos < 0 {
			break
		}
		e.removeCopy(e.Log[pos])
		e.Log = slices.Delete(e.Log, pos, pos+1)
	}
	if arrived && !e.Muted {
		e.announce(m)
	}
	e.emit(object{"k": "item", "item": m})
	if !m.busy() || m.Status == "waiting" || m.Status == "queued" || m.Loaded == 0 {
		e.saveLater()
	}
}
func (e *Engine) failPending() {
	for i := range e.Log {
		x := &e.Log[i]
		if !x.Item.busy() {
			continue
		}
		x.Item.Status = "failed"
		x.Item.Rate = 0
		e.emit(object{"k": "item", "item": x.Item})
	}
}
func (e *Engine) prefs() {
	e.emit(object{"k": "prefs", "color": e.Color, "accent": e.Accent, "motion": e.Motion,
		"alerts": !e.Muted, "previews": e.Previews})
}
func (e *Engine) sync() {
	list := make([]item, len(e.Log))
	for i, x := range e.Log {
		list[i] = x.Item
	}
	e.prefs()
	e.emit(object{"k": "sync", "items": list})
	e.state()
}
