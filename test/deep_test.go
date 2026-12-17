package test_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCLIInspectDeep(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "mendifold.exe")
	build := exec.Command("go", "build", "-mod=readonly", "-o", exe, "./cmd/mendifold")
	build.Dir = ".."
	if log, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, log)
	}
	t.Logf("CLI SHA-256 %x", sha256.Sum256(read(t, exe)))
	app := cli(exe)

	// The coordinate planes precede the sloping face in each shell.
	tetra := func(a point) []triangle {
		b, c, d := a, a, a
		b[0] += 4
		c[1] += 4
		d[2] += 4
		return []triangle{{a, c, b}, {a, b, d}, {c, a, d}, {b, c, d}}
	}
	t.Run("crossing", func(t *testing.T) {
		// Only x+y+z=4 cuts the other shell, along its three faces at
		// x, y or z = 1. Its opposite face lies on x+y+z=7.
		faces := append(tetra(point{}), tetra(point{1, 1, 1})...)
		want := assessment{Valid: true, Triangles: 8, Vertices: 8, Components: 2, BadNormals: 8}
		app.checkDeep(t, faces, want, 4, [][2]int{{3, 4}, {3, 5}, {3, 6}})
	})
	t.Run("touching", func(t *testing.T) {
		// Legal contacts along each shell's edges and at one common vertex.
		faces := append(tetra(point{}), tetra(point{4, 0, 0})...)
		want := assessment{Valid: true, Triangles: 8, Vertices: 7, Components: 2, Contacts: 1, BadNormals: 8}
		app.checkDeep(t, faces, want, 0, nil)
	})
	t.Run("overlap", func(t *testing.T) {
		// A collinear record crosses both interiors. Record 2 reverses 1.
		// Record 3 shares the base of 1 but overlaps beyond that edge.
		faces := []triangle{
			{{1, -1, 0}, {1, 0, 0}, {1, 2, 0}},
			{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}},
			{{0, 4, 0}, {4, 0, 0}, {0, 0, 0}},
			{{4, 0, 0}, {0, 0, 0}, {1, 1, 0}},
		}
		want := assessment{
			Triangles: 4, Vertices: 7, Boundary: 2, Overused: 1,
			Duplicates: 1, Degenerate: 1, Components: 1, BadNormals: 3,
		}
		app.checkDeep(t, faces, want, 2, [][2]int{{1, 3}})
	})
	t.Run("truncated", func(t *testing.T) {
		// Each horizontal layer cuts the vertical triangle and no other layer.
		faces := []triangle{{{0, -2, 0}, {0, 2, 0}, {0, 0, 102}}}
		var pairs [][2]int
		for i := 1; i <= 101; i++ {
			z := float32(i)
			faces = append(faces, triangle{{-4, -4, z}, {4, -4, z}, {0, 4, z}})
			pairs = append(pairs, [2]int{0, i})
		}
		want := assessment{Triangles: 102, Vertices: 306, Boundary: 306, Components: 102, BadNormals: 102}
		app.checkDeep(t, faces, want, 102, pairs)
	})
}

func (app cli) checkDeep(t *testing.T, faces []triangle, before assessment, affected int, pairs [][2]int) {
	t.Helper()
	data := make([]byte, 84+50*len(faces))
	binary.LittleEndian.PutUint32(data[80:], uint32(len(faces)))
	for i, face := range faces {
		if _, err := binary.Encode(data[84+50*i+12:], binary.LittleEndian, face); err != nil {
			t.Fatal(err)
		}
	}
	exit, status := 1, "edge_invalid"
	if before.Valid {
		checkBinary(t, data, len(faces), 3*len(faces)/2, 0, 0)
		exit, status = 0, "edge_valid"
	}
	path := fixture(t, data)
	want := report{Version: 1, Format: "binary", Status: status, Before: before}
	t.Run("v1", func(t *testing.T) {
		if raw := app.inspectJSON(t, path, exit, want); raw != nil {
			t.Fatalf("unexpected v1 intersections: %s", raw)
		}
	})
	t.Run("deep", func(t *testing.T) {
		want.Version = 2
		type intersections struct {
			Pairs    *uint64
			Faces    *int
			Examples [][]*int
		}
		var got intersections
		raw := app.inspectJSON(t, path, exit, want, "--deep")
		examples := min(100, len(pairs))
		if err := json.Unmarshal(raw, &got); err != nil || got.Pairs == nil || *got.Pairs != uint64(len(pairs)) ||
			got.Faces == nil || *got.Faces != affected || got.Examples == nil || len(got.Examples) != examples {
			t.Fatalf("intersections: got %s (%v), want %d pairs affecting %d faces and %d examples", raw, err, len(pairs), affected, examples)
		}
		remaining := make(map[[2]int]bool)
		for _, p := range pairs {
			remaining[p] = true
		}
		for _, ids := range got.Examples {
			if len(ids) != 2 || ids[0] == nil || ids[1] == nil {
				t.Fatalf("expected pairs of integer record IDs: %s", raw)
			}
			p := [2]int{*ids[0], *ids[1]}
			if !remaining[p] {
				t.Fatalf("unexpected or repeated pair %v", p)
			}
			delete(remaining, p)
		}
		if len(pairs) > 100 {
			var repeat intersections
			again := app.inspectJSON(t, path, exit, want, "--deep")
			if err := json.Unmarshal(again, &repeat); err != nil || !reflect.DeepEqual(got, repeat) {
				t.Fatalf("intersections changed on repeat: %s vs %s (%v)", raw, again, err)
			}
		}
	})
}

// cli.run requires v1 and discards fields outside report. Keep the raw object
// here to distinguish omitted fields from explicit nulls in both versions.
func (app cli) inspectJSON(t *testing.T, path string, exit int, want report, flags ...string) json.RawMessage {
	t.Helper()
	args := append([]string{"inspect", "--json", path}, flags...)
	cmd := exec.Command(string(app), args...)
	cmd.Dir = t.TempDir()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit || stderr.Len() != 0 {
		t.Fatalf("%v: want exit %d, got %v, stdout %q stderr %q", args, exit, err, out, stderr.String())
	}
	var got report
	if err := json.Unmarshal(out, &got); err != nil || !bytes.HasSuffix(out, []byte("\n")) || got != want {
		t.Fatalf("%v: got %q (%v), want %+v", args, out, err, want)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(out, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"after", "output", "reason"} {
		if string(fields[key]) != "null" {
			t.Fatalf("expected explicit null for %s in %s", key, out)
		}
	}
	return fields["intersections"]
}
