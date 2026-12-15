package main

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPatchGuards(t *testing.T) {
	for _, tc := range []struct {
		name         string
		edge         float64
		c, d         testPoint
		subdivisions int
		reason       string
	}{
		{"face count", .001, testPoint{0, -.001}, testPoint{0, 0, -.001}, 8, "face-count"},
		{"extent of thin feature", .0001, testPoint{0, -.2}, testPoint{0, 0, -1e-8}, 0, "extent"},
		{"area of thin feature", .001, testPoint{0, -.08}, testPoint{0, -.08, -.01}, 0, "area"},
		{"volume", .01, testPoint{0, -.01}, testPoint{0, 0, -.013}, 0, "volume"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := testPoint{}, testPoint{tc.edge}
			parent := tetra(a, b, testPoint{0, 10}, testPoint{0, 0, 10})
			patch := tetra(a, b, tc.c, tc.d)
			for range tc.subdivisions {
				i := len(patch) - 1
				f := patch[i]
				p := scale(add(add(f[0], f[1]), f[2]), 1.0/3)
				patch = append(patch[:i], testFace{f[0], f[1], p}, testFace{f[1], f[2], p}, testFace{f[2], f[0], p})
			}
			area, extent, volume := testMeasure(patch)
			t.Logf("patch faces %d, area %.9g, extent %.9g, absolute oriented volume %.9g",
				len(patch), area, extent, math.Abs(volume))
			in := testFile(t, "input.stl", asciiFixture(append(parent, patch...)))
			out := filepath.Join(t.TempDir(), "out.stl")
			r := assessCommand(t, 3, "repair", "--output", out, "--json", in)
			if r.Reason == nil || !strings.Contains(*r.Reason, tc.reason) {
				t.Fatalf("wanted %q guard: %+v", tc.reason, r)
			}
			t.Log(*r.Reason)
			requireAbsent(t, out)
		})
	}
}

func add(a, b testPoint) testPoint           { return testPoint{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale(a testPoint, k float64) testPoint { return testPoint{a[0] * k, a[1] * k, a[2] * k} }
func length(p testPoint) float64             { return math.Hypot(math.Hypot(p[0], p[1]), p[2]) }

// Measure synthetic test inputs independently of the repair engine.
func testMeasure(faces []testFace) (area, extent, volume float64) {
	origin := faces[0][0]
	lo, hi := origin, origin
	for _, f := range faces {
		for _, p := range f {
			for i, x := range p {
				lo[i] = min(lo[i], x)
				hi[i] = max(hi[i], x)
			}
		}
		u, v := add(f[1], scale(f[0], -1)), add(f[2], scale(f[0], -1))
		n := testPoint{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		area += length(n) * .5
		for i := range n {
			volume += (f[0][i] - origin[i]) * n[i] / 6
		}
	}
	return area, length(add(hi, scale(lo, -1))), volume
}

func bipyramidWithShortEdges(step float64) ([]testFace, []testPoint) {
	ring := make([]testPoint, 24)
	for i := range ring {
		ring[i] = testPoint{float64(i) * step, 0, 0}
	}
	ring = append(ring, testPoint{5, 0, 0}, testPoint{5, 10, 0}, testPoint{0, 10, 0})
	var parent []testFace
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		parent = append(parent, testFace{p, q, {2, 5, 10}}, testFace{q, p, {2, 5, -10}})
	}
	return parent, ring
}

func TestAggregateDiscardGuard(t *testing.T) {
	for _, tc := range []struct {
		name   string
		n      int
		step   float64
		reason string
	}{
		{"one patch", 1, .001, ""},
		{"22 patches", 22, .001, ""},
		{"count guard", 23, .001, "patch count"},
		{"face guard", 22, .001, "face count"},
		{"area guard", 22, .001, "area"},
		{"volume guard", 22, .01, "volume"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent, ring := bipyramidWithShortEdges(tc.step)
			area, extent, _ := testMeasure(parent)
			var patches []testFace
			for i := range tc.n {
				p, q := ring[i], ring[i+1]
				c, d := add(p, testPoint{0, -.0002}), add(p, testPoint{0, 0, -.0002})
				if tc.reason == "area" {
					c = add(p, testPoint{0, -.12})
					lo, hi := 0.0, .02
					for range 30 {
						h := (lo + hi) / 2
						d = add(p, testPoint{0, -.12, -h})
						if patchArea, _, _ := testMeasure(tetra(p, q, c, d)); patchArea < 2.5e-6*area {
							lo = h
						} else {
							hi = h
						}
					}
				}
				if tc.reason == "volume" {
					c = add(p, testPoint{0, -.02})
					h := 6 * 1.6e-11 * (extent * extent * extent) / (.02 * tc.step)
					d = add(p, testPoint{0, 0, -h})
				}
				patch := tetra(p, q, c, d)
				if tc.reason == "face count" {
					for range 3 {
						i := len(patch) - 1
						f := patch[i]
						m := scale(add(add(f[0], f[1]), f[2]), 1.0/3)
						patch = append(patch[:i], testFace{f[0], f[1], m}, testFace{f[1], f[2], m}, testFace{f[2], f[0], m})
					}
				}
				patches = append(patches, patch...)
			}
			in := testFile(t, "input.stl", asciiFixture(append(slices.Clone(parent), patches...)))
			out := filepath.Join(t.TempDir(), "out.stl")
			exit := 0
			if tc.reason != "" {
				exit = 3
			}
			r := assessCommand(t, exit, "repair", "--output", out, "--json", in)
			if tc.reason != "" {
				want := "aggregate patch discard " + tc.reason + " guard"
				if r.Reason == nil {
					t.Fatal("missing guard diagnostic")
				}
				if !strings.Contains(*r.Reason, want) {
					t.Fatalf("wanted %q, got %v", want, *r.Reason)
				}
				t.Log(*r.Reason)
				requireAbsent(t, out)
			} else {
				counts(t, r.After, map[string]int{"triangles": len(parent), "overincident_edges": 0})
			}
		})
	}
}
