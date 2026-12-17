package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Fi5t/mendifold/internal/mesh"
)

// IX6: cancel after a successful assessment. The CLI must never print a
// plausible partial (or empty) report when the requested scan failed.
func TestScanFailureAfterAssessment(t *testing.T) {
	input, err := mesh.Parse(t.Context(), asciiFixture(baseTetra()))
	if err != nil {
		t.Fatal(err)
	}
	before, err := input.Assess(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, flag := range []string{"--deep", "--independent-solids"} {
		for _, mode := range []string{"text", "json"} {
			t.Run(flag+"/"+mode, func(t *testing.T) {
				args := []string{"inspect", flag, "model.stl"}
				if mode == "json" {
					args = append(args, "--json")
				}
				o, err := parseOptions(args)
				if err != nil {
					t.Fatal(err)
				}
				var out, diag bytes.Buffer
				cmd := command{stdout: &out, stderr: &diag}
				exit := cmd.complete(ctx, o, input, before)
				if exit != 4 || out.Len() != 0 || !strings.Contains(diag.String(), context.Canceled.Error()) {
					t.Fatalf("exit=%d stdout=%q stderr=%q", exit, out.String(), diag.String())
				}
			})
		}
	}
}

func TestDeepASCIIContacts(t *testing.T) {
	base := testFace{{}, {4}, {0, 4}}
	for _, tc := range []struct {
		name  string
		other testFace
		pairs int
	}{
		{"vertex in interior", testFace{{1, 1}, {1, 2, 1}, {2, 1, 1}}, 1},
		{"crossing beyond shared vertex", testFace{{}, {1, 1, -1}, {1, 1, 1}}, 1},
		{"vertex only", testFace{{}, {1, 2, 1}, {2, 1, 1}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := testFile(t, "contact.stl", asciiFixture([]testFace{base, tc.other}))
			code, out, errText := invoke("inspect", "--json", "--deep", input)
			var got struct {
				Intersections *struct{ Pairs int }
			}
			if code != 1 || errText != "" || json.Unmarshal([]byte(out), &got) != nil ||
				got.Intersections == nil || got.Intersections.Pairs != tc.pairs {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out, errText)
			}
		})
	}
}

func TestDeepSeparateShells(t *testing.T) {
	faces := append(baseTetra(), tetra(testPoint{2}, testPoint{3}, testPoint{2, 1}, testPoint{2, 0, 1})...)
	input := testFile(t, "separate.stl", asciiFixture(faces))
	code, out, errText := invoke("inspect", "--deep", input)
	if code != 0 || errText != "" || !strings.Contains(out, "Intersecting face pairs: 0, affected faces: 0") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, out, errText)
	}
}

func TestBoundaryRefusalLocation(t *testing.T) {
	a, b, c := testPoint{2, 3, 4}, testPoint{5, 6, 7}, testPoint{8, 0, 1}
	input := testFile(t, "open.stl", asciiFixture([]testFace{{}, {a, b, c}, {c, b, a}}))
	dst := filepath.Join(t.TempDir(), "out.stl")
	r := assessCommand(t, 3, "repair", "--output", dst, "--json", input)
	if r.Status != "unresolved" || r.Output != nil || r.Reason == nil ||
		!strings.Contains(*r.Reason, "source face 1 (zero-based), edge [2 3 4] to [5 6 7]") {
		t.Fatalf("missing boundary location: %+v", r)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("expected no output, stat error: %v", err)
	}
}

func TestDeepInspect(t *testing.T) {
	// The flat record and reversed copy stay in the ordinary assessment.
	// The two crossing triangles keep their original input record numbers.
	faces := []testFace{
		{},
		{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}},
		{{0, 4, 0}, {4, 0, 0}, {0, 0, 0}},
		{{1, 1, -1}, {1, 1, 1}, {2, 1, 0}},
	}
	input := testFile(t, "cross.stl", binaryFixture(faces))
	code, out, errText := invoke("inspect", input, "--deep")
	if code != 1 || errText != "" || !strings.Contains(out, "Intersecting face pairs: 1, affected faces: 2") {
		t.Fatalf("deep text exit=%d stdout=%q stderr=%q", code, out, errText)
	}
	code, out, errText = invoke("inspect", "--deep", "--json", "--", input)
	var got struct {
		response
		Intersections struct {
			Pairs    int
			Faces    int
			Examples [][2]int
		}
	}
	if code != 1 || errText != "" || json.Unmarshal([]byte(out), &got) != nil {
		t.Fatalf("deep JSON exit=%d stdout=%q stderr=%q", code, out, errText)
	}
	hits := got.Intersections
	if got.Version != 2 || got.Status != "edge_invalid" || hits.Pairs != 1 || hits.Faces != 2 ||
		len(hits.Examples) != 1 || hits.Examples[0] != [2]int{1, 3} {
		t.Fatalf("unexpected deep report %s", out)
	}
	counts(t, got.Before, map[string]int{"duplicate_faces": 1, "degenerate_faces": 1})
}

func TestDeepUsage(t *testing.T) {
	for _, args := range [][]string{
		{"inspect", "--deep", "--deep", "input"},
		{"inspect", "--deep=true", "input"},
		{"repair", "--deep", "--output", "output", "input"},
	} {
		if code, out, errText := invoke(args...); code != 2 || out != "" || !strings.Contains(errText, "--deep") {
			t.Errorf("%v exit=%d stdout=%q stderr=%q", args, code, out, errText)
		}
	}
}
