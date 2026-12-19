//go:build !windows && (!darwin || !cgo)

package link

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyExclusive(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "original")
	dst := filepath.Join(dir, "incoming")
	if err := os.WriteFile(src, []byte("conteúdo"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(copyAcrossVolumes(src, dst), os.ErrExist) {
		t.Fatal("existing target")
	}
	if data, _ := os.ReadFile(dst); string(data) != "old" {
		t.Fatal("clobber")
	}
	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
	if err := copyAcrossVolumes(src, dst); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dst); string(data) != "conteúdo" {
		t.Fatal("copy")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal("orphan", err)
	}
}
