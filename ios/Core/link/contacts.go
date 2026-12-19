package link

import (
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Only the active conversation is rewritten on a transfer. The encrypted
// index changes last, so a failed switch leaves the old slot usable.
type contact struct{ ID, Name, IP string }
type archive struct {
	Paired trust
	Log    []entry
}

const maxContacts = 40

func (v *store) loadContact(c contact) (archive, error) {
	var a archive
	if !valid(c.ID, 32) {
		return a, badPacket
	}
	if err := v.read("Chat-"+c.ID, &a); err != nil {
		return a, err
	}
	t := a.Paired
	if !valid(t.Token, 64) || t.Name == "" || t.Name != c.Name || t.Client && !valid(t.Pin, 64) || len(a.Log) > 150 {
		return a, badPacket
	}
	for _, x := range a.Log {
		if !valid(x.Item.ID, 32) || x.Item.busy() || x.File != "" && !safeLeaf(x.File) {
			return a, badPacket
		}
	}
	return a, nil
}
func (v *store) checkContacts(keep map[string]bool) error {
	if v.Slot == "" {
		v.Slot = random(16)
	}
	if !valid(v.Slot, 32) || len(v.Others) > maxContacts {
		return badPacket
	}
	seen := map[string]bool{v.Slot: true}
	for _, c := range v.Others {
		if seen[c.ID] {
			return badPacket
		}
		seen[c.ID] = true
		a, err := v.loadContact(c)
		if err != nil {
			return err
		}
		for _, x := range a.Log {
			if x.Temporary && x.File != "" && x.Item.Status == "done" {
				keep[x.Item.ID] = true
			}
		}
	}
	return nil
}
func (v *store) contacts() []object {
	out := make([]object, 0, len(v.Others))
	for _, c := range v.Others {
		out = append(out, object{"id": c.ID, "name": c.Name, "ip": c.IP})
	}
	return out
}
func (e *Engine) switchContact(id string) {
	if id == e.Slot || (id == "" && e.Paired.Token == "") {
		e.sync()
		return
	}
	for _, x := range e.Log {
		if x.Item.busy() {
			e.toast("Termine ou cancele os envios antes de trocar de aparelho.")
			return
		}
	}
	next := e.library
	next.Others = slices.Clone(e.Others)
	if id == "" {
		if len(next.Others) >= maxContacts-1 {
			e.toast("Remova um vínculo antes de adicionar outro aparelho.")
			return
		}
		next.Paired = trust{}
		next.Log = nil
		next.Slot = random(16)
	} else {
		i := slices.IndexFunc(next.Others, func(c contact) bool { return c.ID == id })
		if i < 0 {
			e.toast("Aparelho indisponível.")
			return
		}
		a, err := e.loadContact(next.Others[i])
		if err != nil {
			e.toast("Não foi possível abrir essa conversa.")
			return
		}
		next.Others = slices.Delete(next.Others, i, i+1)
		next.Paired = a.Paired
		next.Log = a.Log
		next.Slot = id
	}
	if t := e.Paired; t.Token != "" {
		if e.put("Chat-"+e.Slot, archive{t, e.Log}) != nil {
			e.toast("Não consegui guardar a conversa. Confira o espaço livre.")
			return
		}
		next.Others = append([]contact{{e.Slot, t.Name, t.IP}}, next.Others...)
	}
	if e.put("Library", next) != nil {
		e.toast("A troca foi cancelada. A conversa foi mantida.")
		return
	}
	e.drop()
	e.cancelRetry()
	e.library = next
	if id != "" {
		_ = os.Remove(filepath.Join(e.root, "Chat-"+id+".dat"))
	}
	e.enabled = true
	e.failure = ""
	e.allowAfter = time.Time{}
	e.resetListeners()
	e.schedule(250 * time.Millisecond)
	e.sync()
}
