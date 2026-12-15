package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDestinationPrecedesRepair(t *testing.T) {
	open := testFile(t, "open.stl", asciiFixture(baseTetra()[:1]))
	kept := testFile(t, "existing.stl", []byte("kept"))
	missing := filepath.Join(t.TempDir(), "missing", "out.stl")
	for _, out := range []string{kept, missing} {
		code, stdout, stderr := invoke("repair", "--json", "--output", out, open)
		if code != 4 || stdout != "" || !strings.Contains(stderr, filepath.Dir(out)) {
			t.Errorf("destination %q should fail before boundary refusal, got %d %q %q", out, code, stdout, stderr)
		}
	}
	malformed := testFile(t, "bad.stl", nil)
	code, stdout, stderr := invoke("repair", "--json", "--output", kept, malformed)
	if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "malformed STL: ") || string(fileBytes(t, kept)) != "kept" {
		t.Errorf("malformed input should precede preflight, got %d %q %q", code, stdout, stderr)
	}
}

func TestCLIVersion(t *testing.T) {
	code, stdout, stderr := invoke("--version")
	if code != 0 || stdout != "mendifold dev\n" || stderr != "" {
		t.Fatalf("version: %d %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = invoke("--version", "input.stl")
	if code != 2 || stdout != "" || stderr == "" {
		t.Fatalf("extra argument: %d %q %q", code, stdout, stderr)
	}
}

func TestCLIHelpAndText(t *testing.T) {
	code, stdout, stderr := invoke("--help")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "mendifold repair --output OUTPUT.stl") {
		t.Fatalf("help: %d %q %q", code, stdout, stderr)
	}
	open := testFile(t, "open.stl", asciiFixture(baseTetra()[:1]))
	code, stdout, stderr = invoke("inspect", open)
	want := "edge_invalid (ascii input): 1 triangles, 3 vertices, 3 boundary edges, 0 overincident edges, 0 winding conflicts, 0 duplicates, 0 degenerates, 0 disconnected vertex links, 1 edge-connected components, 1 stored normal mismatches\n"
	if code != 1 || stderr != "" || stdout != want {
		t.Fatalf("text assessment: %d %q %q", code, stdout, stderr)
	}
}
