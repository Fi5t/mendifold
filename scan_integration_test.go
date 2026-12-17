package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// IX2 with a collinear record at 0 and a drawable reversed copy of 1 at 2.
const scanPrefix = `solid
facet normal 0 0 0 outer loop vertex 0 0 0 vertex 1 0 0 vertex 2 0 0 endloop endfacet
facet normal 0 0 0 outer loop vertex 4 0 0 vertex 0 4 0 vertex 0 0 4 endloop endfacet
facet normal 0 0 0 outer loop vertex 0 0 4 vertex 0 4 0 vertex 4 0 0 endloop endfacet
facet normal 0 0 0 outer loop vertex 1 1 1 vertex 1 5 1 vertex 5 1 1 endloop endfacet
`

// Complete two tetrahedra with axis intercepts at 4, the second translated
// by (1,1,1). Only x+y+z=4 (record 1) cuts the planes z,y,x=1 (records
// 3,5,6). A second flat at 4 changes the offset partway through the hits.
const scanShells = scanPrefix + `facet normal 0 0 0 outer loop vertex 1 1 1 vertex 1 1 1 vertex 1 1 5 endloop endfacet
facet normal 0 0 0 outer loop vertex 1 1 1 vertex 5 1 1 vertex 1 1 5 endloop endfacet
facet normal 0 0 0 outer loop vertex 1 5 1 vertex 1 1 1 vertex 1 1 5 endloop endfacet
facet normal 0 0 0 outer loop vertex 5 1 1 vertex 1 5 1 vertex 1 1 5 endloop endfacet
facet normal 0 0 0 outer loop vertex 0 0 0 vertex 0 4 0 vertex 4 0 0 endloop endfacet
facet normal 0 0 0 outer loop vertex 0 0 0 vertex 4 0 0 vertex 0 0 4 endloop endfacet
facet normal 0 0 0 outer loop vertex 0 4 0 vertex 0 0 0 vertex 0 0 4 endloop endfacet
endsolid`

func scanImport(t *testing.T, a *App, job, data string) *Document {
	t.Helper()
	doc, err := a.Import(job, "input.stl", base64.StdEncoding.EncodeToString([]byte(data)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func scanPreview(t *testing.T, a *App, job, source string) *Document {
	t.Helper()
	doc, err := a.Preview(job, source, "binary")
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func scanSave(t *testing.T, a *App, id string) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "saved.stl")
	a.chooseOutput = func(string) (string, error) { return path, nil }
	if saved, err := a.Save(id); err != nil || saved.Path != path {
		t.Fatalf("Save(%q) = %+v, %v", id, saved, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func scanBaseline(t *testing.T, a *App, preview *Document) ([]byte, func()) {
	t.Helper()
	before, err := json.Marshal(preview)
	if err != nil {
		t.Fatal(err)
	}
	saved := scanSave(t, a, preview.ID)
	return saved, func() {
		t.Helper()
		if after, err := json.Marshal(preview); err != nil || !bytes.Equal(before, after) {
			t.Fatalf("scan changed preview: %v", err)
		}
		if !bytes.Equal(saved, scanSave(t, a, preview.ID)) {
			t.Fatal("scan changed saved bytes")
		}
	}
}

// Compare the wire values directly. Decoding into Go arrays could silently
// pad short pairs, discard extra IDs or conflate missing fields with zero.
func checkDesktopScan(t *testing.T, a *App, job, id string, pairs, faces int, examples, drawable [][2]int) {
	t.Helper()
	got, err := a.Scan(job, id)
	if err != nil || got == nil {
		t.Fatalf("Scan(%q, %q) = %+v, %v", job, id, got, err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"document": id, "pairs": pairs, "faces": faces, "examples": examples, "drawable": drawable,
	}
	if len(fields) != len(want) {
		t.Errorf("unexpected scan keys in %s", raw)
	}
	for key, value := range want {
		expected, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(fields[key], expected) {
			t.Errorf("Scan(%q).%s = %s, want %s", id, key, fields[key], expected)
		}
	}
}

// Check every example against the independent record-to-drawable mapping.
// The CLI determines traversal order, including which examples fit the cap.
func scanParity(t *testing.T, cli string, a *App, doc *Document, data []byte, exit, faces int, hits map[[2]int][2]int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "model.stl")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(cli, "inspect", "--deep", "--json", path)
	raw, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit {
		t.Fatalf("deep inspect: %v, want exit %d, stdout %s", err, exit, raw)
	}
	var report struct {
		Intersections struct {
			Pairs, Faces int
			Examples     [][2]int
		}
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	deep := report.Intersections
	if deep.Pairs != len(hits) || deep.Faces != faces || deep.Examples == nil || len(deep.Examples) != min(100, len(hits)) {
		t.Fatalf("deep inspect = %+v, want %d pairs on %d faces", deep, len(hits), faces)
	}
	drawable := make([][2]int, len(deep.Examples))
	seen := make(map[[2]int]bool)
	for i, pair := range deep.Examples {
		indices, ok := hits[pair]
		if !ok || seen[pair] {
			t.Fatalf("unexpected or repeated CLI pair %v", pair)
		}
		seen[pair] = true
		drawable[i] = indices
	}
	checkDesktopScan(t, a, "scan-"+doc.ID, doc.ID, deep.Pairs, deep.Faces, deep.Examples, drawable)
}

func TestDesktopScanCLIParity(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "mendifold.exe")
	if output, err := exec.Command("go", "build", "-mod=readonly", "-o", cli, "./cmd/mendifold").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	t.Run("prefixed", func(t *testing.T) {
		const input = scanPrefix + "endsolid"
		a := NewApp()
		source := scanImport(t, a, "load", input)
		scanParity(t, cli, a, source, []byte(input), 1, 2, map[[2]int][2]int{{1, 3}: {0, 2}})
	})
	t.Run("comparison", func(t *testing.T) {
		a := NewApp()
		source := scanImport(t, a, "load", scanShells)
		preview := scanPreview(t, a, "preview", source.ID)
		before, checkPreview := scanBaseline(t, a, preview)
		scanParity(t, cli, a, source, []byte(scanShells), 1, 4, map[[2]int][2]int{
			{1, 3}: {0, 2}, {1, 5}: {0, 3}, {1, 6}: {0, 4},
		})
		checkPreview()
		scanParity(t, cli, a, preview, before, 0, 4, map[[2]int][2]int{
			{0, 1}: {0, 1}, {0, 2}: {0, 2}, {0, 3}: {0, 3},
		})
		checkPreview()
	})
	t.Run("limit", func(t *testing.T) {
		// One vertical triangle cuts 101 disjoint horizontal layers.
		// Descending heights distinguish traversal order from sorted IDs.
		var stl strings.Builder
		stl.WriteString("solid\nfacet normal 0 0 0 outer loop vertex 0 -2 0 vertex 0 2 0 vertex 0 0 102 endloop endfacet\n")
		hits := make(map[[2]int][2]int)
		for i := 1; i <= 101; i++ {
			z := 102 - i
			fmt.Fprintf(&stl, "facet normal 0 0 0 outer loop vertex -4 -4 %d vertex 4 -4 %d vertex 0 4 %d endloop endfacet\n", z, z, z)
			hits[[2]int{0, i}] = [2]int{0, i}
		}
		stl.WriteString("endsolid")
		a := NewApp()
		doc := scanImport(t, a, "load", stl.String())
		scanParity(t, cli, a, doc, []byte(stl.String()), 1, 102, hits)
	})
	t.Run("zero", func(t *testing.T) {
		a := NewApp()
		doc := scanImport(t, a, "load", tetra)
		scanParity(t, cli, a, doc, []byte(tetra), 1, 0, nil)
	})
}

func TestDesktopScanCancelRetry(t *testing.T) {
	a := NewApp()
	source := scanImport(t, a, "load", scanShells)
	preview := scanPreview(t, a, "preview", source.ID)
	_, checkPreview := scanBaseline(t, a, preview)
	progress := false
	a.progress = func(job, stage string) {
		if job != "cancel" || stage == "" {
			t.Errorf("unexpected progress %q %q", job, stage)
		}
		progress = true
		a.Cancel(job)
	}
	got, err := a.Scan("cancel", preview.ID)
	if !progress || got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled scan = %+v, %v, progress = %v", got, err, progress)
	}
	checkPreview()
	a.progress = func(string, string) { a.Cancel("cancel") }
	pairs := [][2]int{{0, 1}, {0, 2}, {0, 3}}
	checkDesktopScan(t, a, "retry", preview.ID, 3, 4, pairs, pairs)
	checkPreview()
}

func TestDesktopScanDocumentLifetime(t *testing.T) {
	a := NewApp()
	reject := func(job, id string) {
		t.Helper()
		if got, err := a.Scan(job, id); err == nil || got != nil {
			t.Fatalf("Scan(%q, %q) = %+v, %v, want rejection without result", job, id, got, err)
		}
	}
	reject("empty", "")
	source := scanImport(t, a, "load", scanShells)
	first := scanPreview(t, a, "first", source.ID)
	second := scanPreview(t, a, "second", source.ID)
	reject("missing", "")
	reject("forged", "unknown")
	reject("superseded", first.ID)
	pairs := [][2]int{{0, 1}, {0, 2}, {0, 3}}
	checkDesktopScan(t, a, "current", second.ID, 3, 4, pairs, pairs)

	// Scanning must preserve the rollback point for a late preview cancellation.
	a.Cancel("second")
	reject("rolled-back", second.ID)
	checkDesktopScan(t, a, "restored", first.ID, 3, 4, pairs, pairs)

	var replacement *Document
	a.progress = func(job, stage string) {
		if job == "in-flight" && replacement == nil {
			replacement = scanImport(t, a, "replace", tetra)
		}
	}
	got, err := a.Scan("in-flight", source.ID)
	if replacement == nil || got != nil || err == nil {
		t.Fatalf("replaced scan = %+v, %v, replaced = %v", got, err, replacement != nil)
	}
	reject("stale-source", source.ID)
	reject("stale-candidate", first.ID)
	checkDesktopScan(t, a, "replacement", replacement.ID, 0, 0, [][2]int{}, [][2]int{})
}
