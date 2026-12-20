//go:build linux || darwin

package main

import "testing"

func TestNoticeQueue(t *testing.T) {
	q := &queue{}
	q.push(`{"k":"prefs","alerts":true,"previews":true}`)
	q.push(`{"k":"arrival","body":"mensagem privada"}`)
	for i := 0; i < 420; i++ {
		q.push(`{"k":"item","item":{"s":"running"}}`)
	}
	var list []nativeNotice
	read := func() {
		q.deliverNotices(func(n nativeNotice) { list = append(list, n) }, func() { t.Fatal("unexpected activation") })
	}
	read()
	if len(list) != 2 || list[1].Body != "mensagem privada" {
		t.Fatal("notice lost on resync", list)
	}
	q.push(`{"k":"arrival","body":"não mostrar"}`)
	q.push(`{"k":"prefs","alerts":true,"previews":false}`)
	q.push(`{"k":"arrival","body":"Nova mensagem"}`)
	read()
	if len(list) != 4 || !list[2].Clear || list[3].Body != "Nova mensagem" {
		t.Fatal("stale preview", list)
	}
	q.push(`{"k":"prefs","alerts":false,"previews":false}`)
	q.push(`{"k":"arrival","body":"silencioso"}`)
	read()
	if len(list) != 5 || !list[4].Clear {
		t.Fatal("muted notification", list)
	}
}
