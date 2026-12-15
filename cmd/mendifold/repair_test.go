package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fileBytes(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func requireAbsent(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Lstat(p); !os.IsNotExist(err) {
		t.Fatalf("%s should be absent: %v", p, err)
	}
}

func TestRepairSupportedDefects(t *testing.T) {
	a, b, c, d := testPoint{}, testPoint{.001}, testPoint{0, 10}, testPoint{0, 0, 10}
	parent := tetra(a, b, c, d)
	tiny := tetra(a, b, testPoint{0, -.001, 0}, testPoint{0, 0, -.001})
	disjoint := tetra(testPoint{2}, testPoint{2.001}, testPoint{2, -.001}, testPoint{2, 0, -.001})
	pinched := tetra(a, testPoint{-1}, testPoint{0, -1}, testPoint{0, 0, -1})
	reversed := slices.Clone(parent)
	reversed[0][0], reversed[0][1] = reversed[0][1], reversed[0][0]
	for _, tc := range []struct {
		name                    string
		faces                   []testFace
		n, split, pinches, over int
	}{
		{"winding", reversed, 4, 1, 0, 0},
		{"duplicate and degenerate", append(slices.Clone(parent), testFace{a, b, c}, testFace{a, b, {.002}}), 4, 1, 0, 3},
		{"four distinct edge uses", append(slices.Clone(parent), tiny...), 4, 1, 0, 1},
		{"disjoint tiny shell", append(slices.Clone(parent), disjoint...), 8, 2, 0, 0},
		{"vertex contact", append(slices.Clone(parent), pinched...), 8, 2, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := testFile(t, "input.stl", binaryFixture(tc.faces))
			dir := t.TempDir()
			out, out2, out3 := filepath.Join(dir, "one.stl"), filepath.Join(dir, "two.stl"), filepath.Join(dir, "three.stl")
			r := assessCommand(t, 0, "repair", "--json", "--output", out, input)
			if r.Status != "repaired" || r.After["edge_valid"] != true || r.Output == nil || *r.Output != out || r.Reason != nil {
				t.Fatalf("bad repair report %+v", r)
			}
			counts(t, r.Before, map[string]int{"overincident_edges": tc.over})
			counts(t, r.After, map[string]int{"triangles": tc.n, "edge_connected_components": tc.split, "disconnected_vertex_links": tc.pinches, "stored_normal_mismatches": 0})
			if tc.over == 1 {
				counts(t, r.Before, map[string]int{"duplicate_faces": 0, "degenerate_faces": 0})
				for i := range parent {
					start := 84 + 50*i + 12
					if !bytes.Equal(fileBytes(t, out)[start:start+36], fileBytes(t, input)[start:start+36]) {
						t.Fatal("retained parent changed")
					}
				}
			}
			r2 := assessCommand(t, 0, "repair", "--json", "--output", out2, input)
			r3 := assessCommand(t, 0, "repair", "--json", "--output", out3, out)
			if !bytes.Equal(fileBytes(t, out), fileBytes(t, out2)) || !bytes.Equal(fileBytes(t, out), fileBytes(t, out3)) {
				t.Fatal("repair is nondeterministic or changes repaired bytes")
			}
			counts(t, r2.After, map[string]int{"triangles": tc.n})
			counts(t, r3.After, map[string]int{"triangles": tc.n})
		})
	}
}

func TestSerializedRepairAndConversion(t *testing.T) {
	input := testFile(t, "ascii.stl", asciiFixture(baseTetra()))
	bin := filepath.Join(t.TempDir(), "b.stl")
	txt := filepath.Join(t.TempDir(), "a.stl")
	assessCommand(t, 0, "repair", "--output", bin, "--format", "binary", "--json", input)
	r := assessCommand(t, 0, "inspect", "--json", bin)
	if r.Format != "binary" {
		t.Fatal(r.Format)
	}
	assessCommand(t, 0, "repair", "--output", txt, "--format", "ascii", "--json", bin)
	r = assessCommand(t, 0, "inspect", "--json", txt)
	if r.Format != "ascii" {
		t.Fatal(r.Format)
	}

	collapse := tetra(testPoint{1}, testPoint{1 + 1e-10}, testPoint{1, 1}, testPoint{1, 0, 1})
	coarse := testFile(t, "collapse.stl", asciiFixture(collapse))
	bad := filepath.Join(t.TempDir(), "bad.stl")
	r = assessCommand(t, 3, "repair", "--json", "--output", bad, "--format", "binary", coarse)
	if r.After == nil || r.After["edge_valid"] != false || r.Reason == nil || !strings.Contains(*r.Reason, "serializ") {
		t.Fatalf("missing serialized collapse assessment: %+v", r)
	}
	requireAbsent(t, bad)
}

func TestRepairRefusals(t *testing.T) {
	base := baseTetra()
	other := tetra(testPoint{}, testPoint{1}, testPoint{0, -1}, testPoint{0, 0, -1})
	for _, tc := range []struct {
		name, reason string
		faces        []testFace
	}{
		{"opening", "boundary", base[:3]},
		{"ambiguous closed parts", "ownership", append(slices.Clone(base), other...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := testFile(t, "input.stl", binaryFixture(tc.faces))
			out := filepath.Join(t.TempDir(), "out.stl")
			r := assessCommand(t, 3, "repair", "--output", out, "--json", input)
			if r.Reason == nil || !strings.Contains(*r.Reason, tc.reason) {
				t.Fatalf("missing reason for %s: %+v", tc.name, r)
			}
			requireAbsent(t, out)
		})
	}
}

func TestCLISafety(t *testing.T) {
	data := binaryFixture(baseTetra())
	input := testFile(t, "input.stl", data)
	dir := t.TempDir()
	link := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "missing"), link); err != nil {
		t.Fatal(err)
	}
	hardLink := filepath.Join(dir, "hardlink")
	if err := os.Link(input, hardLink); err != nil {
		t.Fatal(err)
	}
	existing := testFile(t, "kept.stl", []byte("keep me"))
	for _, tc := range []struct {
		exit int
		args []string
	}{
		{4, []string{"inspect", "--json", filepath.Join(dir, "missing")}},
		{2, []string{"inspect", "--nope", input}},
		{2, []string{"repair", "--json", input}},
		{4, []string{"repair", "--output", input, "--json", input}},
		{4, []string{"repair", "--output", link, "--json", input}},
		{4, []string{"repair", "--output", hardLink, "--json", input}},
		{4, []string{"repair", "--output", existing, "--json", input}},
		{4, []string{"repair", "--output", filepath.Join(dir, "missing", "out.stl"), "--json", input}},
	} {
		exit, out, errText := invoke(tc.args...)
		if exit != tc.exit || out != "" || errText == "" {
			t.Errorf("%v exit=%d stdout=%q stderr=%q", tc.args, exit, out, errText)
		}
	}
	if !bytes.Equal(data, fileBytes(t, input)) || string(fileBytes(t, existing)) != "keep me" {
		t.Fatal("source or existing output changed")
	}
	out := filepath.Join(dir, "race.stl")
	start := make(chan struct{})
	result := make(chan int, 2)
	for range 2 {
		go func() {
			<-start
			exit, _, _ := invoke("repair", "--output", out, "--json", input)
			result <- exit
		}()
	}
	close(start)
	a, b := <-result, <-result
	if min(a, b) != 0 || max(a, b) != 4 {
		t.Fatalf("concurrent writers returned %d, %d", a, b)
	}
	assessCommand(t, 0, "inspect", "--json", out)
	temps, err := filepath.Glob(filepath.Join(dir, ".mendifold-*"))
	if err != nil || len(temps) > 0 {
		t.Fatalf("temporary files remain: %v (%v)", temps, err)
	}
}
