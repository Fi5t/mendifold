// Run from the repository root with go test -count=1 -v ./test.
package test_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type cli string

func TestCLI(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "mendifold.exe")
	build := exec.Command("go", "build", "-mod=readonly", "-o", exe, "./cmd/mendifold")
	build.Dir = ".."
	if log, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, log)
	}
	t.Logf("CLI SHA-256 %x", sha256.Sum256(read(t, exe)))
	app := cli(exe)
	t.Run("sample", app.sample)
	t.Run("tetrahedron", app.tetrahedron)
	t.Run("refusals", app.refusals)
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Never hand the command a path to a repository fixture.
func fixture(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "user mesh.dat")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !bytes.Equal(read(t, path), data) {
			t.Errorf("CLI modified %s", path)
		}
	})
	return path
}

// Public JSON v1 fields from docs/cli.md.
type assessment struct {
	Valid      bool `json:"edge_valid"`
	Triangles  int  `json:"triangles"`
	Vertices   int  `json:"vertices"`
	Boundary   int  `json:"boundary_edges"`
	Overused   int  `json:"overincident_edges"`
	Winding    int  `json:"inconsistent_winding_edges"`
	Duplicates int  `json:"duplicate_faces"`
	Degenerate int  `json:"degenerate_faces"`
	Contacts   int  `json:"disconnected_vertex_links"`
	Components int  `json:"edge_connected_components"`
	BadNormals int  `json:"stored_normal_mismatches"`
}

type report struct {
	Version        int    `json:"schema_version"`
	Format         string `json:"input_format"`
	Status         string
	Before         assessment
	After          *assessment
	Output, Reason *string
}

func (app cli) run(t *testing.T, exit int, args ...string) report {
	t.Helper()
	cmd := exec.Command(string(app), args...)
	cmd.Dir = t.TempDir()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit {
		t.Fatalf("%v: want exit %d, got %v\nstdout %q\nstderr %q", args, exit, err, stdout.String(), stderr.String())
	}
	var r report
	if exit == 2 || exit == 4 {
		if stdout.Len() != 0 || strings.TrimSpace(stderr.String()) == "" {
			t.Errorf("%v: expected only a diagnostic on stderr, got stdout %q stderr %q", args, stdout.String(), stderr.String())
		}
		return r
	}
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil || r.Version != 1 ||
		!bytes.HasSuffix(stdout.Bytes(), []byte("\n")) || stderr.Len() != 0 {
		t.Fatalf("%v: expected only JSON v1 on stdout, got stdout %q stderr %q (%v)", args, stdout.String(), stderr.String(), err)
	}
	return r
}

func (app cli) inspect(t *testing.T, path, format string, want assessment) {
	t.Helper()
	exit, status := 1, "edge_invalid"
	if want.Valid {
		exit, status = 0, "edge_valid"
	}
	r := app.run(t, exit, "inspect", "--json", path)
	if r.Status != status || r.Format != format || r.Before != want || r.After != nil || r.Output != nil || r.Reason != nil {
		t.Fatalf("inspect %s: got %+v, want %s %s %+v", path, r, format, status, want)
	}
}

func (app cli) repair(t *testing.T, path, format, force string, before, after assessment) []byte {
	t.Helper()
	dest := filepath.Join(t.TempDir(), filepath.Base(path)+" copy.stl")
	args := []string{"repair", "--json", "--output", dest}
	if force != "" {
		args = append(args, "--format", force)
	}
	r := app.run(t, 0, append(args, path)...)
	if r.Status != "repaired" || r.Format != format || r.Output == nil || *r.Output != dest ||
		r.Reason != nil || r.Before != before || r.After == nil {
		t.Fatalf("unexpected repair report: %+v, want %s input %+v and output %s", r, format, before, dest)
	}
	if *r.After != after {
		t.Fatalf("repair: got %+v, want %+v", *r.After, after)
	}
	if force != "" {
		format = force
	}
	app.inspect(t, dest, format, after)
	return read(t, dest)
}

func (app cli) sample(t *testing.T) {
	raw := read(t, "../internal/mesh/testdata/broken.stl")
	input := fixture(t, raw)
	before := assessment{Triangles: 28192, Vertices: 13978, Overused: 128, Contacts: 8, Components: 1}
	after := assessment{Valid: true, Triangles: 28070, Vertices: 14005, Contacts: 23, Components: 1}
	source := checkBinary(t, raw, before.Triangles, 42032, 128, 29)
	app.inspect(t, input, "binary", before)
	saved := app.repair(t, input, "binary", "", before, after)
	output := checkBinary(t, saved, after.Triangles, 42105, 0, 0)
	// 198 discarded faces and 71 replaced by 147 split faces.
	if kept := retained(source, output); kept != 27923 {
		t.Errorf("retained %d oriented input triangles, want 27923", kept)
	}
	t.Logf("sample SHA-256 %x, repaired SHA-256 %x", sha256.Sum256(raw), sha256.Sum256(saved))
}

func (app cli) tetrahedron(t *testing.T) {
	// One flipped face, a reversed copy of the base and a collinear face.
	input := fixture(t, ascii("021", "013", "123", "230", "012", "014"))
	before := assessment{
		Triangles: 6, Vertices: 5, Overused: 3, Winding: 2,
		Duplicates: 1, Degenerate: 1, Components: 1, BadNormals: 5,
	}
	after := assessment{Valid: true, Triangles: 4, Vertices: 4, Components: 1}
	app.inspect(t, input, "ascii", before)
	text := app.repair(t, input, "ascii", "", before, after)
	checkASCII(t, text)
	bin := app.repair(t, input, "ascii", "binary", before, after)
	faces := checkBinary(t, bin, 4, 6, 0, 0)
	checkCorners(t, faces)
	if repeat := app.repair(t, input, "ascii", "binary", before, after); !bytes.Equal(bin, repeat) {
		t.Error("repeated repair changed the binary STL")
	}
}

func (app cli) refusals(t *testing.T) {
	open := ascii("021")
	closed := ascii("021", "013", "123", "203")
	// These distinct ASCII vertices merge when rounded to binary32.
	collapse := bytes.ReplaceAll(closed, []byte("vertex 3 2 3"), []byte("vertex 1.0000000001 2 3"))
	for _, tc := range []struct {
		name   string
		data   []byte
		exit   int
		reason string
		before assessment
	}{
		{"malformed", bytes.TrimSuffix(open, []byte("endsolid test\n")), 2, "", assessment{}},
		{"open", open, 3, "boundary", assessment{Triangles: 1, Vertices: 3, Boundary: 3, Components: 1, BadNormals: 1}},
		{"conversion", collapse, 3, "serializ", assessment{Valid: true, Triangles: 4, Vertices: 4, Components: 1, BadNormals: 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, tc.name+".stl")
			r := app.run(t, tc.exit, "repair", "--json", "--format", "binary", "--output", dest, fixture(t, tc.data))
			if tc.exit == 3 && (r.Status != "unresolved" || r.Output != nil || r.Reason == nil ||
				!strings.Contains(*r.Reason, tc.reason) || r.Format != "ascii" ||
				r.Before != tc.before || r.After == nil || r.After.Valid) {
				t.Errorf("expected unresolved %s on %+v, got %+v", tc.reason, tc.before, r)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Errorf("expected empty destination directory, got %v (%v)", entries, err)
			}
		})
	}
	t.Run("existing", func(t *testing.T) {
		sentinel := fixture(t, []byte("do not overwrite"))
		app.run(t, 4, "repair", "--json", "--output", sentinel, fixture(t, closed))
	})
}
