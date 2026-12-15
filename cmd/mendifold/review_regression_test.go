package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Fi5t/mendifold/internal/mesh"
)

func TestPatchVolumeGuardsAcrossScales(t *testing.T) {
	origin, shared := testPoint{}, testPoint{.009}
	tetraParent := tetra(origin, shared, testPoint{0, 11}, testPoint{0, 0, 11})
	largePatch := tetra(origin, shared, testPoint{0, -.011}, testPoint{0, 0, -.014})

	const edgeLength = .01
	const patchWidth = .02
	const patchVolumeRatio = 1.6e-11
	parent, ring := bipyramidWithShortEdges(edgeLength)
	diagonal := math.Sqrt(5*5 + 10*10 + 20*20)
	height := 6 * patchVolumeRatio * (diagonal * diagonal * diagonal) / (edgeLength * patchWidth)
	var patches []testFace
	for i := range 22 {
		p, q := ring[i], ring[i+1]
		patches = append(patches, tetra(p, q, add(p, testPoint{0, -patchWidth}), add(p, testPoint{0, 0, -height}))...)
	}

	for _, size := range []struct {
		name   string
		factor float64
	}{
		{"unit", 1},
		{"small", 1e-100},
		{"cubic underflow", 1e-120},
		{"square underflow", 1e-180},
		{"square overflow", 1e180},
	} {
		t.Run(size.name, func(t *testing.T) {
			for _, tc := range []struct {
				name            string
				parent, patches []testFace
				reason          string
			}{
				{"one oversized patch", tetraParent, largePatch, "volume guard (6.1360475e-11 > 2e-11)"},
				{"single eligible patch", parent, patches[:4], ""},
				{"18 eligible patches", parent, patches[:18*4], ""},
				{"22 eligible patches exceed aggregate", parent, patches, "aggregate patch discard volume guard (3.04e-10 > 3e-10)"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					faces := append(slices.Clone(tc.parent), tc.patches...)
					for i := range faces {
						for j, p := range faces[i] {
							faces[i][j] = scale(p, size.factor)
						}
					}
					in := testFile(t, "input.stl", asciiFixture(faces))
					out := filepath.Join(t.TempDir(), "out.stl")
					if tc.reason != "" {
						r := assessCommand(t, 3, "repair", "--output", out, "--json", in)
						if r.Status != "unresolved" || r.Output != nil || r.Reason == nil || !strings.Contains(*r.Reason, tc.reason) {
							t.Fatalf("expected %q, got %+v", tc.reason, r)
						}
						requireAbsent(t, out)
						return
					}
					r := assessCommand(t, 0, "repair", "--output", out, "--json", in)
					counts(t, r.Before, map[string]int{"overincident_edges": len(tc.patches) / 4})
					counts(t, r.After, map[string]int{"triangles": len(tc.parent), "overincident_edges": 0, "edge_connected_components": 1})
					assessCommand(t, 0, "inspect", "--json", out)
				})
			}
		})
	}
}

func TestRepairCleanupWarning(t *testing.T) {
	in := testFile(t, "input.stl", asciiFixture(baseTetra()))
	for _, mode := range []string{"text", "json"} {
		t.Run(mode, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "copy.stl")
			args := []string{"repair", "--output", dst, in}
			if mode == "json" {
				args = append(args, "--json")
			}
			publisher := mesh.NewPublisher()
			var temp string
			publisher.Remove = func(name string) error {
				temp = name
				return os.ErrPermission
			}
			var stdout, stderr bytes.Buffer
			exit := runWithPublisher(args, &stdout, &stderr, publisher)
			if exit != 0 || temp == "" || !strings.Contains(stderr.String(), "warning") || !strings.Contains(stderr.String(), temp) {
				t.Fatalf("exit %d, stderr %q", exit, stderr.String())
			}
			if mode == "json" {
				var r report
				if err := json.Unmarshal(stdout.Bytes(), &r); err != nil || r.Status != "repaired" || r.Output == nil ||
					*r.Output != dst || r.After == nil || !r.After.EdgeValid || r.Reason != nil {
					t.Fatalf("invalid success report %q: %v", stdout.String(), err)
				}
			} else if !strings.HasPrefix(stdout.String(), "repaired ") || !strings.Contains(stdout.String(), dst) {
				t.Fatalf("invalid text report %q", stdout.String())
			}
			got, err := os.ReadFile(dst)
			if err != nil || len(got) == 0 {
				t.Fatal("missing published STL", err)
			}
			staged, err := os.ReadFile(temp)
			if err != nil || !bytes.Equal(staged, got) {
				t.Fatal("destination differs from verified bytes", err)
			}
			assessCommand(t, 0, "inspect", "--json", dst)
			stdout.Reset()
			stderr.Reset()
			if exit := runWithPublisher(args, &stdout, &stderr, publisher); exit != 4 || stdout.Len() != 0 {
				t.Fatalf("retry must refuse replacement: exit %d, stdout %q", exit, stdout.String())
			}
		})
	}
}

func TestRepairReportsPublishedOnAssessmentWriteFailure(t *testing.T) {
	in := testFile(t, "input.stl", asciiFixture(baseTetra()))
	sink, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	_, writeErr := sink.WriteString("unwritable")
	if writeErr == nil {
		t.Fatal("read-only stdout accepted a write")
	}
	for _, tc := range []struct {
		name    string
		options []string
	}{
		{"text", nil},
		{"json", []string{"--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "published.stl")
			args := append([]string{"repair", "--output", out}, tc.options...)
			args = append(args, in)
			var stderr bytes.Buffer
			exit := run(args, sink, &stderr)
			if exit != 4 {
				t.Fatalf("write failure exited %d, want 4", exit)
			}
			r := assessCommand(t, 0, "inspect", "--json", out)
			counts(t, r.Before, map[string]int{"triangles": 4, "stored_normal_mismatches": 0})
			normalPath := filepath.Join(t.TempDir(), "normal.stl")
			assessCommand(t, 0, "repair", "--output", normalPath, "--json", in)
			if !bytes.Equal(fileBytes(t, out), fileBytes(t, normalPath)) {
				t.Fatal("committed STL differs from normal repair")
			}
			got := stderr.String()
			if !strings.Contains(got, out) || !strings.Contains(got, "already published") || !strings.Contains(got, writeErr.Error()) {
				t.Fatalf("stderr must report the committed destination and the write error, got %q", got)
			}
		})
	}
}
