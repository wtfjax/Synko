package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateDataBoundary(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "Synko")
	temp := filepath.Join(root, "Staging")
	other := filepath.Join(base, "Synko 2")
	for _, d := range []string{temp, other} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{root, base, temp} {
		if !overlapsPrivate(d, root) {
			t.Fatal("allowed private data via", d)
		}
	}
	if overlapsPrivate(other, root) {
		t.Fatal("denied sibling")
	}
	alias := filepath.Join(base, "alias")
	if os.Symlink(temp, alias) == nil && !overlapsPrivate(alias, root) {
		t.Fatal("alias")
	}
}
