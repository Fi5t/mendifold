package mesh

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"testing"
)

func TestIntersections(t *testing.T) {
	t.Parallel()
	base := triangle{{}, {4}, {0, 4}}
	flat := triangle{{1, 1}, {2, 1}, {3, 1}}
	crossing := triangle{{1, 1, -1}, {1, 1, 1}, {1, 2, 1}}
	for _, tc := range []struct {
		name  string
		faces []triangle
		want  Intersections
	}{
		{"empty", nil, Intersections{Examples: [][2]int{}}},
		{"all degenerate", []triangle{flat, {}}, Intersections{Examples: [][2]int{}}},
		{"closed tetrahedron", baseTetra(), Intersections{Examples: [][2]int{}}},
		{"shared vertex only", []triangle{base, {{}, {-2}, {0, -2}}}, Intersections{Examples: [][2]int{}}},
		{"shared edge only", []triangle{base, {{4}, {}, {0, -2}}}, Intersections{Examples: [][2]int{}}},
		{"overlapping boxes only", []triangle{base, {{3, 3}, {4, 3}, {3, 4}}}, Intersections{Examples: [][2]int{}}},
		{"shared edge with excess overlap", []triangle{base, {{4}, {}, {1, 1}}}, Intersections{1, 2, [][2]int{{0, 1}}}},
		{"crossing with original record IDs", []triangle{
			flat, base, {base[1], base[2], base[0]}, {base[2], base[1], base[0]}, crossing, crossing,
		}, Intersections{1, 2, [][2]int{{1, 4}}}},
		{"nonzero cross product below floating-point range", []triangle{
			{{}, {4e-170}, {0, 4e-170}}, {{4e-170}, {}, {1e-170, 1e-170}},
		}, Intersections{1, 2, [][2]int{{0, 1}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := Input{facets: toFacets(tc.faces)}
			got, err := in.Intersections(t.Context())
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Intersections() = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestIntersectionsMatchesExactContact(t *testing.T) {
	t.Parallel()
	check := func(t *testing.T, a, b triangle) {
		t.Helper()
		if normal(a) == (point{}) || normal(b) == (point{}) {
			return
		}
		if slices.Contains(b[:], a[0]) && slices.Contains(b[:], a[1]) && slices.Contains(b[:], a[2]) {
			return // The scan removes duplicate permutations before testing contact.
		}
		want := Intersections{Examples: [][2]int{}}
		if forbiddenContact(a, b) {
			want = Intersections{1, 2, [][2]int{{0, 1}}}
		}
		for _, faces := range [][2]triangle{{a, b}, {b, a}} {
			in := Input{facets: toFacets(faces[:])}
			got, err := in.Intersections(t.Context())
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("Intersections(%v) = %+v, %v; exact predicate wants %+v", faces, got, err, want)
			}
		}
	}

	t.Run("adversarial", func(t *testing.T) {
		tiny := math.SmallestNonzeroFloat64
		huge := math.MaxFloat64
		wide := float64(1<<40 - 1)
		base := triangle{{}, {4}, {0, 4}}
		for _, pair := range [][2]triangle{
			{base, {{1, 1, tiny}, {2, 1, tiny}, {1, 2, tiny}}},
			{base, {{1, 1, -tiny}, {1, 1, tiny}, {1, 2, tiny}}},
			{base, {{4}, {}, {1, 1, tiny}}},
			{base, {{4}, {}, {1, 1}}},
			{base, {{4}, {}, {1, -1}}},
			{base, {{}, {2, -1}, {2, 1}}},
			{base, {{1, 0}, {3, 0}, {1, -1}}},
			{base, {{-1, 1}, {4, 1}, {2, 1, 1}}},
			{{{0, 0}, {6, 0}, {3, 6}}, {{0, 4}, {6, 4}, {3, -2}}},
			{base, {{4}, {5, 1}, {5, -1}}},
			{base, {{2, 2}, {5, 3}, {3, 5}}},
			{base, {{1, 0, -1}, {1, 0, 1}, {1, -1}}},
			{{{-huge}, {huge}, {0, huge}}, {{0, 1, -tiny}, {0, 1, tiny}, {0, 2}}},
			{{{}, {8 * tiny}, {0, 8 * tiny}}, {{tiny, tiny, -tiny}, {tiny, tiny, tiny}, {tiny, 2 * tiny, tiny}}},
			{{{-wide, -wide, -wide}, {wide, wide - 1, wide - 2}, {wide - 1, wide - 2, wide - 3}},
				{{-wide, -wide, -wide}, {wide, wide - 1, wide - 2}, {wide - 2, wide - 3, wide - 4}}},
			{{{-wide, -wide}, {wide, -wide}, {0, wide}}, {{0, -1, -wide}, {0, -1, wide}, {0, 1, wide}}},
		} {
			check(t, pair[0], pair[1])
		}
	})

	t.Run("random", func(t *testing.T) {
		random := rand.New(rand.NewPCG(43, 571))
		for i := range 1800 {
			var a, b triangle
			exponent := []int{-1074, -360, 0, 250, 980}[i%5]
			for _, face := range []*triangle{&a, &b} {
				for j := range face {
					for k := range face[j] {
						shift := exponent
						if i%2 == 0 && random.IntN(2) == 0 {
							shift += 36 // Mix small and large values near the 40-bit limit.
						}
						(*face)[j][k] = math.Ldexp(float64(random.IntN(17)-8), shift)
					}
					if i%3 == 0 {
						(*face)[j][2] = 0
					}
				}
			}
			if i%4 == 0 {
				b[0] = a[2]
			}
			if i%7 == 0 {
				b[1] = a[0]
			}
			if triangleBounds(a).overlaps(triangleBounds(b)) {
				check(t, a, b)
			}
		}
	})
}

func TestIntersectionsCountsBeyondExampleLimit(t *testing.T) {
	t.Parallel()
	faces := overlappingTriangles(16)
	// These two triangles only intersect each other. Their face IDs are
	// encountered after query 0 has already begun emitting examples.
	faces = append(faces, triangle{{9, -1}, {11, -1}, {10, 2}}, triangle{{9, -1}, {11, -1}, {10, 3}})
	in := Input{facets: toFacets(faces)}
	got, err := in.Intersections(t.Context())
	if err != nil || got.Pairs != 121 || got.Faces != 18 || len(got.Examples) != 100 {
		t.Fatalf("Intersections() = {%d pairs, %d faces, %d examples}, %v; want {121, 18, 100}",
			got.Pairs, got.Faces, len(got.Examples), err)
	}
	seen := make(map[[2]int]bool)
	for _, pair := range got.Examples {
		if pair[0] < 0 || pair[0] >= pair[1] || pair[1] >= 16 || seen[pair] {
			t.Fatalf("unexpected example %v", pair)
		}
		seen[pair] = true
	}
	again, err := in.Intersections(t.Context())
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatalf("repeated scan changed results: %+v, %v", again, err)
	}
}

func TestIntersectionsCancellation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		faces      []triangle
		checkpoint int
	}{
		{"empty", nil, 1},
		{"no eligible faces", make([]triangle, 16), 8},
		{"lattice encoding", overlappingTriangles(4), 8},
		{"pair traversal", overlappingTriangles(4), 23},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := Input{facets: toFacets(tc.faces)}
			got, err := in.Intersections(cancelAfter(t, tc.checkpoint))
			if !errors.Is(err, context.Canceled) || got.Pairs != 0 || got.Faces != 0 || got.Examples != nil {
				t.Fatalf("Intersections() = %+v, %v; want cancellation without a partial result", got, err)
			}
		})
	}
}

func overlappingTriangles(n int) []triangle {
	faces := make([]triangle, n)
	for i := range faces {
		faces[i] = triangle{{-1, -1}, {1, -1}, {0, float64(n - i)}}
	}
	return faces
}

func parallelFaces(outlier bool) []triangle {
	faces := make([]triangle, 240)
	for i := range faces {
		k := float64(i + 1)
		faces[i] = triangle{{k}, {0, k}, {0, 0, k}}
	}
	if outlier {
		faces = append(faces, triangle{{10000, 0, 10000}, {10001, 0, 10000}, {10000, 0x1p-60, 10000}})
	}
	return faces
}

func TestIntersectionsMixedScale(t *testing.T) {
	// Keep every pair in one leaf to make the traversal order explicit.
	// Some pairs fit a local lattice and others require arbitrary precision.
	faces := []triangle{
		{{}, {4}, {0, 4}},
		{{1, 1, -1}, {1, 1, 1}, {1, 2, 1}},
		{{1, 1, -0x1p-60}, {1, 1, 0x1p-60}, {1, 2, 0x1p-60}},
		{{2, 1, -1}, {2, 1, 1}, {2, 2, 1}},
	}
	var want [][2]int
	for i, a := range faces {
		for j := i + 1; j < len(faces); j++ {
			if forbiddenContact(a, faces[j]) {
				want = append(want, [2]int{i, j})
			}
		}
	}
	got, err := (Input{facets: toFacets(faces)}).Intersections(t.Context())
	if err != nil || got.Pairs != uint64(len(want)) || got.Faces != len(faces) || !slices.Equal(got.Examples, want) {
		t.Fatalf("mixed scan = %+v, %v; expected %v", got, err, want)
	}
}

func BenchmarkIntersections(b *testing.B) {
	b.Run("parallel", func(b *testing.B) {
		benchmarkIntersections(b, Input{facets: toFacets(parallelFaces(false))}, 0)
	})
	b.Run("parallel-outlier", func(b *testing.B) {
		benchmarkIntersections(b, Input{facets: toFacets(parallelFaces(true))}, 0)
	})
	b.Run("separated-10000", func(b *testing.B) {
		faces := make([]triangle, 10000)
		for i := range faces {
			x := float64(i * 2)
			faces[i] = triangle{{x}, {x + 1}, {x, 1}}
		}
		benchmarkIntersections(b, Input{facets: toFacets(faces)}, 0)
	})
	b.Run("overlapping-80", func(b *testing.B) {
		benchmarkIntersections(b, Input{facets: toFacets(overlappingTriangles(80))}, 3160)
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
			benchmarkIntersections(b, in, fixture.pairs)
			b.ReportMetric(float64(fixture.pairs), "pairs/op")
		})
	}
}

func benchmarkIntersections(b *testing.B, in Input, wantPairs uint64) {
	b.Helper()
	for b.Loop() {
		got, err := in.Intersections(b.Context())
		if err != nil || got.Pairs != wantPairs {
			b.Fatalf("Intersections() = %d pairs, %v; want %d pairs", got.Pairs, err, wantPairs)
		}
	}
}
