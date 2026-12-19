package link

import (
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// One event loop owns both file jobs. Independent readers and writers keep a
// simultaneous upload and download from deadlocking on full socket buffers.
// Only a single unsent data block is prepared per direction, regardless of size.
type job struct {
	row             entry
	src             *source
	file            *os.File
	hash            hash.Hash
	started, paused bool
	last            time.Time
	previous        int64
	deadline        time.Time
	expected        string
}
type transfer struct {
	*session
	incoming *job
	outgoing []*job
	waiting  map[string]time.Time
	queue    [][]byte
	sending  []byte
	lastPing time.Time
}

func (s *session) transfer() error {
	t := &transfer{session: s, waiting: make(map[string]time.Time), lastPing: time.Now()}
	defer func() {
		if t.incoming != nil {
			t.incoming.close()
		}
		for _, j := range t.outgoing {
			j.close()
		}
	}()
	input := make(chan packet, 3)
	output := make(chan []byte)
	failures := make(chan error, 2)
	go func() {
		for {
			s.conn.SetReadDeadline(time.Now().Add(44 * time.Second))
			p, err := readFrame(s.conn)
			if err != nil {
				failures <- err
				return
			}
			select {
			case input <- p:
			case <-s.ctx.Done():
				return
			}
		}
	}()
	go func() {
		for {
			select {
			case b := <-output:
				s.conn.SetWriteDeadline(time.Now().Add(25 * time.Second))
				if _, err := s.conn.Write(b); err != nil {
					failures <- err
					return
				}
			case <-s.ctx.Done():
				return
			}
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		if len(t.queue) > 128 {
			return badPacket
		}
		if len(t.queue) == 0 && t.sending == nil {
			t.prepare()
		}
		var send chan []byte
		var next []byte
		control := len(t.queue) > 0
		if control {
			next = t.queue[0]
		} else if j := t.first(); j != nil && !j.paused {
			next = t.sending
		}
		if next != nil {
			send = output
		}
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case err := <-failures:
			return err
		case p := <-input:
			if err := t.receive(p); err != nil {
				return err
			}
		case c := <-s.commands:
			t.command(c)
		case now := <-tick.C:
			t.tick(now)
		case send <- next:
			if control {
				t.queue[0] = nil
				t.queue = t.queue[1:]
			} else {
				j := t.first()
				j.row.Item.Loaded += int64(len(next) - 36)
				t.sending = nil
				t.progress(j)
			}
		}
	}
}
func (t *transfer) tick(now time.Time) {
	if now.Sub(t.lastPing) > 9*time.Second {
		t.post(object{"k": "ping"})
		t.lastPing = now
	}
	for id, due := range t.waiting {
		if now.After(due) {
			t.ack(id, "failed")
		}
	}
	for _, j := range []*job{t.first(), t.incoming} {
		if j != nil && !j.paused && !j.deadline.IsZero() && now.After(j.deadline) {
			t.abort(j, "failed", true)
		}
	}
}
func (t *transfer) post(m object) {
	buf, err := encode(m)
	if err != nil {
		t.cancel()
		return
	}
	t.queue = append(t.queue, buf)
}
func (t *transfer) control(k, id string) { t.post(object{"k": k, "id": id}) }
func (t *transfer) first() *job {
	if len(t.outgoing) == 0 {
		return nil
	}
	return t.outgoing[0]
}
func (t *transfer) lookup(id string) *job {
	if j := t.incoming; j != nil && j.row.Item.ID == id {
		return j
	}
	for _, j := range t.outgoing {
		if j.row.Item.ID == id {
			return j
		}
	}
	return nil
}
func (t *transfer) update(row entry) {
	e := t.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active == t.session {
		e.record(row)
	}
}
func (t *transfer) ack(id, status string) {
	if _, ok := t.waiting[id]; !ok {
		return
	}
	delete(t.waiting, id)
	e := t.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active != t.session {
		return
	}
	if x := e.find(id); x != nil && x.Item.Kind == "text" && x.Item.Out && x.Item.Status == "waiting" {
		x.Item.Status = status
		e.record(*x)
	}
}
func (t *transfer) command(c command) {
	switch c.K {
	case "text":
		text := strings.TrimSpace(c.Text)
		if text == "" || units(text) > 5000 {
			return
		}
		if len(t.waiting) >= 64 {
			t.engine.toast("Aguarde a confirmação das mensagens pendentes.")
			return
		}
		id := random(16)
		t.waiting[id] = time.Now().Add(55 * time.Second)
		t.update(entry{Item: item{ID: id, Kind: "text", Out: true, Name: text, At: time.Now().UnixMilli(), Status: "waiting"}})
		t.post(object{"k": "text", "id": id, "text": text})
	case "file":
		x := c.source
		if len(t.outgoing) >= 48 {
			x.dispose()
			t.engine.toast("A fila de arquivos está cheia.")
			return
		}
		row := entry{Item: item{ID: x.id, Kind: "file", Name: x.name, Out: true, At: time.Now().UnixMilli(), Status: "queued", Size: x.size}}
		j := &job{row: row, src: x, hash: sha256.New()}
		t.outgoing = append(t.outgoing, j)
		t.update(row)
	case "pause", "resume", "cancel":
		t.change(c.ID, c.K, true)
	}
}
func (t *transfer) change(id, k string, local bool) {
	j := t.lookup(id)
	if j == nil {
		return
	}
	if k == "cancel" {
		t.abort(j, "cancelled", local)
		return
	}
	if j.src != nil && (j != t.first() || !j.started || j.expected != "") {
		return
	}
	j.paused = k == "pause"
	j.last = time.Now()
	j.previous = j.row.Item.Loaded
	j.row.Item.Rate = 0
	if j.paused {
		j.row.Item.Status = "paused"
	} else {
		j.row.Item.Status = "running"
		if !j.deadline.IsZero() {
			j.deadline = time.Now().Add(55 * time.Second)
		}
	}
	t.update(j.row)
	if local {
		t.control(k, id)
	}
}
func (j *job) close() {
	if j.file != nil {
		j.file.Close()
		if j.src == nil {
			_ = os.Remove(j.file.Name())
		}
		j.file = nil
	}
	if j.src != nil {
		j.src.dispose()
	}
}
func (t *transfer) finish(j *job, status string) {
	if j == t.incoming {
		t.incoming = nil
	} else {
		for i, x := range t.outgoing {
			if j != x {
				continue
			}
			if i == 0 {
				t.sending = nil
			}
			t.outgoing = append(t.outgoing[:i], t.outgoing[i+1:]...)
			break
		}
	}
	j.row.Item.Status = status
	j.row.Item.Rate = 0
	if status == "done" {
		j.row.Item.SHA = j.expected
		if x := j.src; x != nil {
			// A selection may be 32 GiB. Keep at most 128 MiB of private
			// sent-file copies. User documents and captures are never evicted.
			if x.temp && x.size > 32<<20 {
				j.row.Item.Expired = true
			} else {
				x.keep = true
				j.row.File = x.leaf
				j.row.Temporary = x.temp
			}
		}
	}
	j.close()
	e := t.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active != t.session {
		if j.row.Temporary {
			e.removeCopy(j.row)
		}
		return
	}
	if j.row.Temporary && j.src != nil && j.src.capture {
		// The peer confirmed this digest. Only now expose the identical copy
		// to Files. Preserve the private copy if Documents is unavailable.
		if saved, err := e.publish(j.src.path, j.src.name); err == nil {
			j.row.File = saved
			j.row.Item.Saved = saved
			j.row.Temporary = false
			_ = os.Remove(filepath.Dir(j.src.path))
		} else {
			e.toast("Envio concluído. A cópia ficou temporariamente na conversa. Use Compartilhar para salvá-la.")
		}
	}
	if j.row.Temporary {
		total := j.row.Item.Size
		for i := len(e.Log) - 1; i >= 0; i-- {
			x := &e.Log[i]
			if !x.Temporary || x.Item.Status != "done" {
				continue
			}
			if total+x.Item.Size <= 128<<20 {
				total += x.Item.Size
				continue
			}
			e.removeCopy(*x)
			x.File = ""
			x.Temporary = false
			x.Item.Expired = true
			e.emit(object{"k": "item", "item": x.Item})
		}
	}
	e.record(j.row)
}
func (t *transfer) abort(j *job, status string, notify bool) {
	if notify && (j.src == nil || j.started) {
		t.control("cancel", j.row.Item.ID)
	}
	t.finish(j, status)
}
func (t *transfer) progress(j *job) {
	m := &j.row.Item
	if j.src == nil {
		j.deadline = time.Now().Add(55 * time.Second)
	}
	if elapsed := time.Since(j.last); elapsed >= 230*time.Millisecond || m.Loaded == m.Size {
		if !j.paused {
			m.Rate = int64(float64(m.Loaded-j.previous) / max(.001, elapsed.Seconds()))
		}
		j.last = time.Now()
		j.previous = m.Loaded
		t.update(j.row)
	}
}
func (t *transfer) prepare() {
	j := t.first()
	if j == nil || j.paused || j.expected != "" {
		return
	}
	m := &j.row.Item
	if !j.started {
		j.started = true
		j.deadline = time.Now().Add(28 * time.Second)
		t.post(object{"k": "offer", "id": m.ID, "name": m.Name, "size": m.Size})
		return
	}
	if j.file == nil {
		return
	}
	if m.Loaded == m.Size {
		var extra [1]byte
		if _, err := j.file.Read(extra[:]); err != io.EOF {
			t.abort(j, "failed", true)
			return
		}
		j.expected = hex.EncodeToString(j.hash.Sum(nil))
		j.deadline = time.Now().Add(55 * time.Second)
		t.post(object{"k": "end", "id": m.ID, "sha": j.expected})
		return
	}
	buf := make([]byte, min(int64(blockSize), m.Size-m.Loaded))
	if _, err := io.ReadFull(j.file, buf); err != nil {
		t.abort(j, "failed", true)
		return
	}
	j.hash.Write(buf)
	t.sending = frame(m.ID, buf)
}
func (t *transfer) offer(p packet) error {
	if p.Size == nil || *p.Size < 0 || *p.Size > maxFile || p.Name == "" || units(p.Name) > 256 || t.lookup(p.ID) != nil {
		return badPacket
	}
	e := t.engine
	if t.incoming != nil || !space(e.staging, *p.Size) {
		t.control("cancel", p.ID)
		if t.incoming == nil {
			e.toast("Espaço insuficiente para receber o arquivo.")
		}
		return nil
	}
	file, err := os.CreateTemp(e.staging, "part-")
	if err != nil {
		t.control("cancel", p.ID)
		e.toast("Não foi possível gravar o arquivo.")
		return nil
	}
	j := &job{row: entry{Item: item{ID: p.ID, Kind: "file", Name: clean(p.Name), At: time.Now().UnixMilli(), Status: "running", Size: *p.Size}},
		file: file, hash: sha256.New(), last: time.Now(), deadline: time.Now().Add(55 * time.Second)}
	t.incoming = j
	t.update(j.row)
	t.control("go", p.ID)
	return nil
}
func (t *transfer) accept(j *job, remote string) {
	m := &j.row.Item
	sum := hex.EncodeToString(j.hash.Sum(nil))
	if m.Size != m.Loaded || sum != remote || j.file.Sync() != nil || j.file.Close() != nil {
		t.abort(j, "failed", true)
		return
	}
	e := t.engine
	e.mu.Lock()
	if e.active != t.session {
		e.mu.Unlock()
		return
	}
	leaf, err := e.publish(j.file.Name(), m.Name)
	e.mu.Unlock()
	if err != nil {
		t.abort(j, "failed", true)
		e.toast("Não consegui salvar o arquivo na pasta de recebidos do Synko.")
		return
	}
	j.file = nil
	j.row.File = leaf
	m.Saved = leaf
	j.expected = sum
	t.finish(j, "done")
	t.post(object{"k": "done", "id": m.ID, "sha": sum})
}
func (t *transfer) receive(p packet) error {
	if p.data != nil {
		j := t.incoming
		// Blocks sent immediately before cancellation may still be in flight.
		if j == nil || j.row.Item.ID != p.ID {
			return nil
		}
		m := &j.row.Item
		if int64(len(p.data)) > m.Size-m.Loaded {
			t.abort(j, "failed", true)
			return nil
		}
		if _, err := j.file.Write(p.data); err != nil {
			t.abort(j, "failed", true)
			return nil
		}
		j.hash.Write(p.data)
		m.Loaded += int64(len(p.data))
		t.progress(j)
		return nil
	}
	if p.K == "ping" {
		t.post(object{"k": "pong"})
		return nil
	}
	if p.K == "pong" {
		return nil
	}
	if !valid(p.ID, 32) {
		return badPacket
	}
	if p.K == "text" || p.K == "offer" {
		e := t.engine
		e.mu.Lock()
		duplicate := e.find(p.ID) != nil
		e.mu.Unlock()
		if duplicate {
			return badPacket
		}
	}
	switch p.K {
	case "text":
		if strings.TrimSpace(p.Text) == "" || units(p.Text) > 5000 {
			return badPacket
		}
		t.update(entry{Item: item{ID: p.ID, Name: p.Text, Kind: "text", Status: "done", At: time.Now().UnixMilli()}})
		t.control("ack", p.ID)
	case "ack":
		t.ack(p.ID, "done")
	case "offer":
		return t.offer(p)
	case "go":
		j := t.first()
		if j == nil || j.row.Item.ID != p.ID || !j.started || j.file != nil {
			return nil
		}
		f, err := os.Open(j.src.path)
		if err != nil {
			t.abort(j, "failed", true)
			return nil
		}
		j.file = f
		j.last = time.Now()
		j.deadline = time.Time{}
		if !j.paused {
			j.row.Item.Status = "running"
			t.update(j.row)
		}
	case "end":
		if j := t.incoming; j != nil && j.row.Item.ID == p.ID {
			t.accept(j, p.SHA)
		}
	case "done":
		if j := t.first(); j != nil && j.row.Item.ID == p.ID {
			if j.expected == "" || p.SHA != j.expected {
				t.abort(j, "failed", true)
			} else {
				t.finish(j, "done")
			}
		}
	case "pause", "resume", "cancel":
		t.change(p.ID, p.K, false)
	default:
		return badPacket
	}
	return nil
}
