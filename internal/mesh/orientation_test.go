package mesh

import (
	"context"
	"errors"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func orientationTetra(origin point, size float64, reverse bool) []triangle {
	faces := tetra(origin, add(origin, point{size}), add(origin, point{0, size}), add(origin, point{0, 0, size}))
	if reverse {
		for i := range faces {
			faces[i][1], faces[i][2] = faces[i][2], faces[i][1]
		}
	}
	return faces
}

func orientationInput(faces []triangle) Input {
	facets := make([]facet, len(faces))
	for i, face := range faces {
		facets[i].p = face
	}
	return Input{facets: facets}
}

func TestShellOrientation(t *testing.T) {
	out := orientationTetra(point{}, 8, false)
	in := orientationTetra(point{1, 1, 1}, 1, true)
	far := orientationTetra(point{10}, 8, true)
	flat := triangle{{}, {1}, {2}}
	open := triangle{{1, 1, 1}, {2, 1, 1}, {1, 2, 1}}
	outside := triangle{{6, 6, 6}, {7, 6, 6}, {6, 7, 6}}
	outerCut := triangle{{6, 1, -1}, {6, 1, 2}, {6, 2, 1}}
	inOpenCube := orientationTetra(point{3, 1, 1}, 1, true)
	touch := orientationTetra(point{}, -1, false)
	cross := orientationTetra(point{1, 1, 1}, 8, false)
	sharedEdge := tetra(point{}, point{8}, point{0, -1}, point{0, 0, -1})
	// The inner shell's first vertex casts through the outer apex along +X.
	apex := tetra(point{8}, point{-2, 4, -4}, point{-2, -4, -4}, point{-2, 0, 4})
	apexInner := orientationTetra(point{}, 1, true)
	flipped := slices.Clone(out)
	flipped[0][1], flipped[0][2] = flipped[0][2], flipped[0][1]
	base := triangle{{}, {4}, {0, 4}}
	var bipyramid []triangle
	for i := range 3 {
		a, b := base[i], base[(i+1)%3]
		bipyramid = append(bipyramid, triangle{a, b, {0, 0, 2}}, triangle{b, a, {4, 4, 2}})
	}
	overLimit := append(overlappingTriangles(16), orientationTetra(point{100}, 4, false)...)
	overLimit = append(overLimit, triangle{{101, 1, -1}, {101, 1, 1}, {101, 2, 1}})
	type wantShell struct {
		status, reason string
		records        []int
	}
	const outward = "outward"
	const inward = "likely_inverted"
	const unknown = "indeterminate"
	ids := func(start, end int) []int {
		out := make([]int, end-start)
		for i := range out {
			out[i] = start + i
		}
		return out
	}
	for _, tc := range []struct {
		name  string
		faces []triangle
		want  []wantShell
	}{
		{"SO1 outward with zero normals", out, []wantShell{{outward, "positive", ids(0, 4)}}},
		{"SO1 reversed with zero normals", orientationTetra(point{}, 8, true), []wantShell{{inward, "negative", ids(0, 4)}}},
		{"SO2 equal and opposite", slices.Concat(out, far), []wantShell{{outward, "positive", ids(0, 4)}, {inward, "negative", ids(4, 8)}}},
		{"SO3 nested", slices.Concat(out, in), []wantShell{{unknown, "nested", ids(0, 4)}, {unknown, "nested", ids(4, 8)}}},
		{"SO2 interleaved record IDs", []triangle{far[0], out[0], flat, out[1], far[1], out[2], far[2], out[3], far[3]}, []wantShell{{inward, "negative", []int{0, 4, 6, 8}}, {outward, "positive", []int{1, 3, 5, 7}}}},
		{"SO3 nested with invalid neighbor", slices.Concat(out, in, []triangle{outside}), []wantShell{{unknown, "nested", ids(0, 4)}, {unknown, "nested", ids(4, 8)}, {unknown, "edge", ids(8, 9)}}},
		{"SO3 outer shell also contacted", slices.Concat(out, in, []triangle{outerCut}), []wantShell{{unknown, "contact", ids(0, 4)}, {unknown, "nested", ids(4, 8)}, {unknown, "edge", ids(8, 9)}}},
		{"SO3 uncertain in a defective enclosure", slices.Concat(orientationOpenCube(), inOpenCube), []wantShell{{unknown, "edge", ids(0, 11)}, {unknown, "uncertain", ids(11, 15)}}},
		{"SO3 ray through outer apex", slices.Concat(apex, apexInner), []wantShell{{unknown, "nested", ids(0, 4)}, {unknown, "nested", ids(4, 8)}}},
		{"SO3 contains an open component", append(slices.Clone(out), open), []wantShell{{unknown, "nested", ids(0, 4)}, {unknown, "edge", ids(4, 5)}}},
		{"SO3 overlapping bounds but outside", append(slices.Clone(out), outside), []wantShell{{outward, "positive", ids(0, 4)}, {unknown, "edge", ids(4, 5)}}},
		{"SO3 inside open bounds but outside the surface", slices.Concat(in, out[1:]), []wantShell{{inward, "negative", ids(0, 4)}, {unknown, "edge", ids(4, 7)}}},
		{"SO4 open", out[:3], []wantShell{{unknown, "edge", ids(0, 3)}}},
		{"SO4 local winding", flipped, []wantShell{{unknown, "winding", ids(0, 4)}}},
		{"SO4 self-crossing", bipyramid, []wantShell{{unknown, "intersections", ids(0, 6)}}},
		{"SO4 crossing shells", slices.Concat(out, cross, far), []wantShell{{unknown, "contact", ids(0, 4)}, {unknown, "contact", ids(4, 8)}, {inward, "negative", ids(8, 12)}}},
		{"SO4 shared point", slices.Concat(out, touch), []wantShell{{unknown, "vertex", ids(0, 4)}, {unknown, "vertex", ids(4, 8)}}},
		{"SO4 shared edge", slices.Concat(out, sharedEdge), []wantShell{{unknown, "edge", ids(0, 8)}}},
		{"SO4 pinched closed vertex", orientationPinch(), []wantShell{{unknown, "closed link", ids(0, 12)}}},
		{"SO4 duplicate record", slices.Concat([]triangle{flat}, out, []triangle{out[1]}), []wantShell{{unknown, "duplicate", ids(1, 6)}}},
		{"SO5 unresolved coplanar shell", tetra(point{}, point{1}, point{1, 1}, point{0, 1}), []wantShell{{unknown, "intersections", ids(0, 4)}}},
		{"all flat", []triangle{flat}, []wantShell{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := orientationInput(tc.faces)
			if strings.HasPrefix(tc.name, "SO1") {
				assessment, err := input.Assess(t.Context())
				if err != nil || !assessment.EdgeValid || assessment.InconsistentWindingEdges != 0 {
					t.Fatalf("edge assessment gave %+v, %v", assessment, err)
				}
			}
			intersections, shells, err := input.InspectSolids(t.Context())
			if err != nil || shells == nil || len(shells) != len(tc.want) {
				t.Fatalf("InspectSolids gave %+v, %v", shells, err)
			}
			if plain, err := input.Intersections(t.Context()); err != nil || !reflect.DeepEqual(plain, intersections) {
				t.Fatalf("intersection scan changed: %+v vs %+v, %v", plain, intersections, err)
			}
			for i, want := range tc.want {
				got := shells[i]
				if got.Status != want.status || !strings.Contains(strings.ToLower(got.Reason), want.reason) || !slices.Equal(got.Records, want.records) {
					t.Errorf("shell %d = %+v; want %+v", i, got, want)
				}
			}
		})
	}
	t.Run("forbidden pairs past the examples cap", func(t *testing.T) {
		input := Input{facets: toFacets(overLimit)}
		got, shells, err := input.InspectSolids(t.Context())
		if err != nil || got.Pairs <= 120 || len(got.Examples) != 100 {
			t.Fatalf("InspectSolids gave %+v, %v", got, err)
		}
		for _, pair := range got.Examples {
			if pair[1] >= 16 {
				t.Fatal("test tetrahedron appears in an example")
			}
		}
		shell := shells[len(shells)-2]
		if shell.Status != unknown || !strings.Contains(shell.Reason, "contact") || !slices.Equal(shell.Records, ids(16, 20)) {
			t.Fatalf("crossing tetrahedron = %+v", shell)
		}
	})
}

func orientationSplitTetra() []triangle {
	// Subdivide the base without splitting any of the three side faces.
	return append(orientationTetra(point{}, 12, false)[1:],
		triangle{{}, {0, 6}, {6}},
		triangle{{0, 6}, {0, 12}, {6, 6}},
		triangle{{6}, {6, 6}, {12}},
		triangle{{0, 6}, {6, 6}, {6}})
}

func TestShellOrientationFragmented(t *testing.T) {
	whole := orientationTetra(point{}, 12, false)
	split := orientationSplitTetra()
	for _, tc := range []struct {
		name    string
		origin  point
		reverse bool
		want    string
	}{
		{"inside outward", point{2, 2, 2}, false, "indeterminate"},
		{"inside reversed", point{2, 2, 2}, true, "indeterminate"},
		{"separate outward", point{18, 2, 2}, false, "outward"},
		{"separate reversed", point{18, 2, 2}, true, "likely_inverted"},
		{"outside within bounds", point{6, 6, 6}, false, "outward"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inner := orientationTetra(tc.origin, 1, tc.reverse)
			_, control, err := orientationInput(slices.Concat(whole, inner)).InspectSolids(t.Context())
			if err != nil || len(control) != 2 || control[1].Status != tc.want {
				t.Fatalf("unsplit enclosure = %+v, %v", control, err)
			}
			input := orientationInput(slices.Concat(split, inner))
			hits, shells, err := input.InspectSolids(t.Context())
			if err != nil || len(shells) != 3 || hits.Pairs != 9 || hits.Faces != 7 {
				t.Fatalf("InspectSolids gave %+v, %+v, %v", hits, shells, err)
			}
			if plain, err := input.Intersections(t.Context()); err != nil || !reflect.DeepEqual(plain, hits) {
				t.Fatalf("intersection scan changed: %+v vs %+v, %v", plain, hits, err)
			}
			for i, ids := range [][]int{{0, 1, 2}, {3, 4, 5, 6}, {7, 8, 9, 10}} {
				if !slices.Equal(shells[i].Records, ids) || (i < 2 && shells[i].Status != "indeterminate") {
					t.Errorf("shell %d = %+v, want records %v", i, shells[i], ids)
				}
			}
			if shells[2].Status != tc.want || (tc.want == "indeterminate" && shells[2].Reason != orientationUncertain) {
				t.Errorf("inner shell = %+v, want %s", shells[2], tc.want)
			}
		})
	}
}

func TestShellOrientationPatchContacts(t *testing.T) {
	sides := orientationTetra(point{}, 12, false)[1:]
	inner := orientationTetra(point{2, 2, 2}, 1, false)
	// Supply 120 earlier pairs on a disjoint plane.
	prefix := overlappingTriangles(16)
	for i := range prefix {
		for j := range prefix[i] {
			prefix[i][j][2] = -20
		}
	}
	for _, tc := range []struct {
		name   string
		before []triangle
		base   []triangle
		pairs  uint64
		want   string
	}{
		{"only shared vertex", nil, []triangle{{{}, {1, 8}, {8, 1}}}, 0, "indeterminate"},
		{"through a bridge", nil, []triangle{{{}, {1, 1}, {1, 0.5}}, {{1, 1}, {1, 8}, {8, 1}}}, 0, "indeterminate"},
		{"without the bridge", nil, []triangle{{{1, 1}, {1, 8}, {8, 1}}}, 0, "outward"},
		{"only contacts past cap", prefix, []triangle{{{-1, -1}, {-1, 15}, {15, -1}}}, 123, "indeterminate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := orientationInput(slices.Concat(tc.before, sides, tc.base, inner))
			hits, shells, err := input.InspectSolids(t.Context())
			if err != nil || hits.Pairs != tc.pairs || len(hits.Examples) != min(100, int(tc.pairs)) {
				t.Fatalf("InspectSolids gave %+v, %v", hits, err)
			}
			for _, pair := range hits.Examples {
				if pair[1] >= len(tc.before) {
					t.Fatal("test enclosure appears in an example")
				}
			}
			if last := shells[len(shells)-1]; last.Status != tc.want {
				t.Fatalf("inner shell = %+v, want %s", last, tc.want)
			}
		})
	}
}

func orientationOpenCube() []triangle {
	var faces []triangle
	for axis := range 3 {
		u, v := (axis+1)%3, (axis+2)%3
		for _, plane := range []float64{0, 8} {
			var a point
			a[axis] = plane
			b, c, d := a, a, a
			b[u], c[u], c[v], d[v] = 8, 8, 8, 8
			if plane == 0 {
				b, d = d, b
			}
			faces = append(faces, triangle{a, b, c}, triangle{a, c, d})
		}
	}
	return faces[:len(faces)-1] // Delete the upper triangle on the top face.
}

func orientationPinch() []triangle {
	// A tube capped with one cone at each end. Their coincident tip has
	// two link cycles, even though the surface remains edge-connected.
	a, b, tip := triangle{{2}, {2, 1}, {2, 0, 1}}, triangle{{-2}, {-2, 1}, {-2, 0, 1}}, point{}
	var faces []triangle
	for i := range 3 {
		j := (i + 1) % 3
		faces = append(faces,
			triangle{a[i], a[j], b[j]}, triangle{a[i], b[j], b[i]},
			triangle{a[j], a[i], tip}, triangle{b[i], b[j], tip})
	}
	return faces
}

func TestOrientationVolumeExactZero(t *testing.T) {
	faces := slices.Concat(orientationTetra(point{}, 8, false), orientationTetra(point{16}, 8, true))
	sign, err := orientationInput(faces).shellVolumeSign(t.Context(), []int{0, 1, 2, 3, 4, 5, 6, 7})
	if err != nil || sign != 0 {
		t.Fatalf("equal and opposite volume sum = %d, %v", sign, err)
	}
}

func TestShellOrientationExtremeScale(t *testing.T) {
	for _, exponent := range []int{-1074, -1000, -50, 0, 50, 1000, 1018} {
		size := math.Ldexp(1, exponent)
		input := Input{facets: toFacets(orientationTetra(point{8 * size, -4 * size, 2 * size}, size, true))}
		assessment, err := input.Assess(t.Context())
		if err != nil || !assessment.EdgeValid || assessment.InconsistentWindingEdges != 0 {
			t.Fatalf("SO5 exponent %d: edge assessment gave %+v, %v", exponent, assessment, err)
		}
		_, shells, err := input.InspectSolids(t.Context())
		if err != nil || len(shells) != 1 || shells[0].Status != "likely_inverted" {
			t.Fatalf("SO5 exponent %d: InspectSolids gave %+v, %v", exponent, shells, err)
		}
	}
	faces := tetra(point{}, point{math.Ldexp(1, 1000)}, point{0, math.Ldexp(1, -1000)}, point{0, 0, math.SmallestNonzeroFloat64})
	_, shells, err := (Input{facets: toFacets(faces)}).InspectSolids(t.Context())
	if err != nil || len(shells) != 1 || shells[0].Status != "outward" {
		t.Fatalf("anisotropic tetrahedron gave %+v, %v", shells, err)
	}
}

func TestShellOrientationCancellation(t *testing.T) {
	inner := orientationTetra(point{1, 1, 1}, 1, true)
	t.Run("whole", func(t *testing.T) {
		checkOrientationCancellation(t, orientationInput(slices.Concat(orientationTetra(point{}, 8, false), inner)), 2)
	})
	t.Run("fragmented", func(t *testing.T) {
		checkOrientationCancellation(t, orientationInput(slices.Concat(orientationSplitTetra(), inner)), 3)
	})
}

func checkOrientationCancellation(t *testing.T, input Input, count int) {
	t.Helper()
	for checkpoint := 1; checkpoint <= 2000; checkpoint++ {
		intersections, shells, err := input.InspectSolids(cancelAfter(t, checkpoint))
		if err == nil {
			if len(shells) != count || checkpoint < 100 {
				t.Fatalf("completed at checkpoint %d with %+v", checkpoint, shells)
			}
			return // All cancellation points used by this input were tested.
		}
		if !errors.Is(err, context.Canceled) || intersections.Pairs != 0 || intersections.Faces != 0 || intersections.Examples != nil || shells != nil {
			t.Fatalf("checkpoint %d returned a partial result: %+v, %+v, %v", checkpoint, intersections, shells, err)
		}
	}
	t.Fatal("never reached the end of the scan")
}

func BenchmarkShellOrientation(b *testing.B) {
	faces := make([]triangle, 0, 10000)
	for i := range 2500 {
		faces = append(faces, orientationTetra(point{float64(i * 4)}, 1, i%2 != 0)...)
	}
	input := Input{facets: toFacets(faces)}
	b.Run("separated-2500-shells", func(b *testing.B) {
		for b.Loop() {
			intersections, shells, err := input.InspectSolids(b.Context())
			if err != nil || intersections.Pairs != 0 || len(shells) != 2500 || shells[2499].Status != "likely_inverted" {
				b.Fatalf("InspectSolids gave %d pairs and %d shells, %v", intersections.Pairs, len(shells), err)
			}
		}
	})
	for _, fixture := range []struct {
		name  string
		pairs uint64
	}{
		{"broken", 0},
		{"fixed", 505},
	} {
		b.Run(fixture.name+"-stl", func(b *testing.B) {
			data, err := os.ReadFile("testdata/" + fixture.name + ".stl")
			if err != nil {
				b.Fatal(err)
			}
			in, err := Parse(b.Context(), data)
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				intersections, shells, err := in.InspectSolids(b.Context())
				if err != nil || intersections.Pairs != fixture.pairs || len(shells) == 0 {
					b.Fatalf("InspectSolids gave %d pairs and %d shells, %v", intersections.Pairs, len(shells), err)
				}
			}
			b.ReportMetric(float64(len(in.facets)), "records/op")
		})
	}
}
