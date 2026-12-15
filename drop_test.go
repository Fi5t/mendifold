package main

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeDrop(t *testing.T) {
	a := NewApp()
	path := filepath.Join(t.TempDir(), "moдel 1.STL")
	if err := os.WriteFile(path, []byte(tetra), 0600); err != nil {
		t.Fatal(err)
	}
	for _, paths := range [][]string{nil, {path, path}, {"relative.stl"}, {filepath.Dir(path)}} {
		token := a.queueDrop(paths)
		if _, err := a.Drop("invalid", token); err == nil {
			t.Fatal("accepted invalid drop", paths)
		}
	}
	old := a.queueDrop([]string{path})
	token := a.queueDrop([]string{path})
	for _, invalid := range []string{path, "", old} {
		if _, err := a.Drop("forged", invalid); err == nil {
			t.Fatal("accepted invalid token")
		}
	}
	if d, err := a.Drop("latest", token); err != nil || d.Name != filepath.Base(path) || d.Mesh.Count != 4 {
		t.Fatal("dropped model", err)
	}
	if _, err := a.Drop("replay", token); err == nil {
		t.Fatal("reused drop")
	}
}

func TestViewerBudget(t *testing.T) {
	a := NewApp()
	path := filepath.Join(t.TempDir(), "large.stl")
	const count = 150001
	data := make([]byte, 84+50*count)
	binary.LittleEndian.PutUint32(data[80:], count)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	a.chooseInput = func() (string, error) { return path, nil }
	if _, err := a.Open("big"); err == nil || !strings.Contains(err.Error(), "150,000") {
		t.Fatalf("missing triangle limit: %v", err)
	}
	if err := os.Truncate(path, 24000001); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Open("large"); !errors.Is(err, errSize) {
		t.Fatalf("missing file limit: %v", err)
	}
}
