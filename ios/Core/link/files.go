package link

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³]) *(\.|$)`)
var voiceName = regexp.MustCompile(`^Synko-Voz-([1-9][0-9]{0,2})s-[a-f0-9]{8}\.(webm|m4a)$`)

func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) || strings.ContainsRune("/\\:*?\"<>|", r) {
			return '_'
		}
		return r
	}, s)
	s = strings.TrimRight(strings.TrimSpace(s), ". ")
	if s == "" {
		return "Arquivo"
	}
	if strings.HasPrefix(s, ".") || reserved.MatchString(s) {
		s = "_" + s
	}
	ext := filepath.Ext(s)
	if len(ext) > 20 {
		ext = ""
	}
	name := strings.TrimSuffix(s, ext)
	for len(name+ext) > 195 || units(name+ext) > 155 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return name + ext
}
func safeLeaf(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s && !strings.ContainsAny(s, "\\/:") && s[0] != '.'
}

// Publish only after checking the digest. An existing document (including
// a symlink) is never opened, truncated or replaced.
func (v *store) publish(tmp, name string) (string, error) {
	base := clean(name)
	ext := filepath.Ext(base)
	for i := 0; i < 10000; i++ {
		leaf := base
		if i != 0 {
			leaf = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(base, ext), i+1, ext)
		}
		if !safeLeaf(leaf) {
			return "", badPacket
		}
		dst := filepath.Join(v.documents, leaf)
		err := moveExclusive(tmp, dst)
		if err == nil {
			return leaf, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", fs.ErrExist
}

type source struct {
	id, name, path, leaf string
	size                 int64
	temp, keep, capture  bool
}

func (x *source) dispose() {
	if x.temp && !x.keep {
		_ = os.Remove(x.path)
		_ = os.Remove(filepath.Dir(x.path))
	}
}
func (e *Engine) stage(s *session, name string, f func(*os.File) error) (*source, error) {
	id := random(16)
	dir := filepath.Join(e.sent, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	leaf := clean(name)
	x := &source{id: id, name: leaf, leaf: leaf, path: filepath.Join(dir, leaf), temp: true}
	out, err := os.OpenFile(x.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		err = f(out)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
	}
	if err == nil && s.ctx.Err() == nil {
		if fi, statErr := os.Stat(x.path); statErr == nil && fi.Size() <= maxFile {
			x.size = fi.Size()
			return x, nil
		}
	}
	x.dispose()
	return nil, badPacket
}

type boundedWriter struct {
	ctx              context.Context
	out              *os.File
	used, checkpoint int64
}

func (w *boundedWriter) Write(data []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if w.used+int64(len(data)) > maxFile {
		return 0, badPacket
	}
	if w.used >= w.checkpoint {
		if !space(filepath.Dir(w.out.Name()), int64(len(data))) {
			return 0, io.ErrShortWrite
		}
		w.checkpoint = w.used + (8 << 20)
	}
	n, err := w.out.Write(data)
	w.used += int64(n)
	return n, err
}
func folder(ctx context.Context, path string, out *os.File) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	zw := zip.NewWriter(&boundedWriter{ctx: ctx, out: out})
	var total int64
	var count int
	seen := map[string]bool{}
	err = fs.WalkDir(root.FS(), ".", func(key string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if key == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		count++
		if count > 16000 || len(key) > 2048 || !fs.ValidPath(key) {
			return badPacket
		}
		parts := strings.Split(key, "/")
		for i, p := range parts {
			parts[i] = clean(p)
		}
		name := strings.Join(parts, "/")
		lower := strings.ToLower(name)
		if seen[lower] {
			return badPacket
		}
		seen[lower] = true
		if d.IsDir() {
			_, err = zw.Create(name + "/")
			return err
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > maxFile-total {
			return badPacket
		}
		total += info.Size()
		f, err := root.Open(filepath.FromSlash(key))
		if err != nil {
			return err
		}
		defer f.Close()
		// ZIP Store avoids recompressing videos on a phone.
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return err
		}
		n, err := io.Copy(w, io.LimitReader(f, info.Size()+1))
		if err != nil || n != info.Size() {
			return badPacket
		}
		return nil
	})
	if closeErr := zw.Close(); err == nil {
		err = closeErr
	}
	return err
}

// Import is only called from native picker callbacks during security-scoped
// access. The path is never supplied by JavaScript or by the network peer.
func (e *Engine) Import(sid, path, name string, directory bool) bool {
	e.mu.Lock()
	s := e.active
	ok := e.running && s != nil && s.online && s.token == sid
	e.mu.Unlock()
	if !ok || !filepath.IsAbs(path) {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.IsDir() != directory {
		return false
	}
	if name == "" {
		name = filepath.Base(path)
	}
	if directory {
		name += ".zip"
	} else if !info.Mode().IsRegular() || !space(e.sent, info.Size()) {
		return false
	}
	x, err := e.stage(s, name, func(out *os.File) error {
		if directory {
			return folder(s.ctx, path, out)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		n, err := io.Copy(&boundedWriter{ctx: s.ctx, out: out}, io.LimitReader(f, info.Size()+1))
		if err != nil || n != info.Size() {
			return badPacket
		}
		return nil
	})
	return err == nil && e.enqueue(s, x)
}
func (e *Engine) enqueue(s *session, x *source) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active == s && s.online && e.running && s.ctx.Err() == nil {
		select {
		case s.commands <- command{K: "file", source: x}:
			return true
		default:
		}
	}
	x.dispose()
	return false
}

func header(data []byte, format string) bool {
	if len(data) < 32 || len(data) > maxClip {
		return false
	}
	switch format {
	case "webm":
		return bytes.HasPrefix(data, []byte{0x1a, 0x45, 0xdf, 0xa3})
	case "m4a":
		return string(data[4:8]) == "ftyp"
	case "jpg":
		return bytes.HasPrefix(data, []byte{255, 216, 255})
	}
	return false
}
func (e *Engine) captured(s *session, c command) {
	success := false
	defer func() {
		if c.K == "capture" {
			e.emit(object{"k": "captured", "ok": success})
		} else if !success {
			e.toast("Não consegui preparar o arquivo de teste.")
		}
	}()
	var name string
	var data []byte
	if c.K == "sample" {
		name = "Synko-" + e.platform + "-" + random(3) + ".txt"
		data = []byte("Synko • Arquivo de teste enviado por " + e.name + ".\n")
	} else {
		var err error
		if data, err = base64.StdEncoding.DecodeString(c.Data); err != nil {
			return
		}
		switch c.Type {
		case "voice":
			if c.Seconds < 1 || c.Seconds > 120 || c.Format != "webm" && c.Format != "m4a" || !header(data, c.Format) {
				return
			}
			name = fmt.Sprintf("Synko-Voz-%ds-%s.%s", c.Seconds, random(4), c.Format)
		case "photo":
			if !header(data, "jpg") {
				return
			}
			name = "Synko-Foto-" + random(4) + ".jpg"
		default:
			return
		}
	}
	if !space(e.sent, int64(len(data))) {
		return
	}
	x, err := e.stage(s, name, func(f *os.File) error { _, err := f.Write(data); return err })
	if err != nil {
		return
	}
	// Keep the previewed bytes private and immutable while they are queued.
	// A cancelled recording must not appear in the Files app.
	x.capture = c.K == "capture"
	success = e.enqueue(s, x)
}
func (e *Engine) voice(id string) {
	var data, format string
	defer func() { e.emit(object{"k": "voice", "id": id, "data": data, "format": format}) }()
	e.mu.Lock()
	x := e.find(id)
	if x == nil || x.Item.Size < 32 || x.Item.Size > maxClip {
		e.mu.Unlock()
		return
	}
	name := x.Item.Name
	path := e.path(*x)
	e.mu.Unlock()
	parts := voiceName.FindStringSubmatch(name)
	if len(parts) != 3 || path == "" {
		return
	}
	if secs, _ := strconv.Atoi(parts[1]); secs > 120 {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxClip+1))
	if err != nil || !header(b, parts[2]) {
		return
	}
	data, format = base64.StdEncoding.EncodeToString(b), parts[2]
}
