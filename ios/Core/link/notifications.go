package link

import (
	"strings"
	"unicode"
)

// Native clients receive a short, single-line preview. Never include paths,
// addresses, identifiers from the wire, or user controls for text direction.
func noticeText(s string, limit int) string {
	var b strings.Builder
	spaced, length := false, 0
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			spaced = length > 0
			continue
		}
		if unicode.Is(unicode.Cf, r) && r != '\u200d' {
			continue
		}
		n := 1
		if r > 0xffff {
			n++
		}
		if spaced {
			n++
		}
		if length+n > limit {
			b.WriteRune('…')
			break
		}
		if spaced {
			b.WriteByte(' ')
			spaced = false
		}
		b.WriteRune(r)
		length += n
	}
	return b.String()
}

// Called under the engine lock, only for live arrivals. The callback queues
// work on the host. It must not wait for system permission or for the UI.
func (e *Engine) announce(m item) {
	title, body := label(e.Paired.Name), "Nova mensagem"
	switch m.Kind {
	case "text":
		if e.Previews {
			if text := noticeText(m.Name, 168); text != "" {
				body = text
			}
		}
	case "file":
		if m.Saved == "" || !safeLeaf(m.Saved) {
			return
		}
		body = "Arquivo recebido"
		if e.Previews {
			body += " · " + noticeText(m.Saved, 145)
		}
	default:
		return
	}
	e.emit(object{"k": "arrival", "title": title, "body": body, "contact": e.Slot})
}
