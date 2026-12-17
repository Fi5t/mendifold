package mesh

import (
	"bytes"
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
)

// Omitting the base gives source IDs 0,1,2,3 at origin, X, Z, Y.
func openHoleTetra() []triangle {
	return tetra(point{}, point{8}, point{0, 8}, point{0, 0, 8})[1:]
}

func TestPreviewHoleSelectedOnly(t *testing.T) {
	faces := openHoleTetra()
	for _, tc := range []struct {
		data   []byte
		format string
		binary bool
	}{
		{asciiFixture(faces), "", false},
		{binaryFixture(faces), "", true},
		{asciiFixture(faces), "binary", true},
		{binaryFixture(faces), "ascii", false},
	} {
		source := bytes.Clone(tc.data)
		var refusal *Refusal
		if data, view, err := Preview(t.Context(), tc.data, tc.format); !errors.As(err, &refusal) || refusal.Cause != "open_boundary" || data != nil || !reflect.DeepEqual(view, View{}) {
			t.Fatalf("ordinary repair should refuse either intent: %v", err)
		}
		var first []byte
		for _, ids := range [][]int{{0, 1, 3}, {0, 3, 1}, {1, 0, 3}, {1, 3, 0}, {3, 0, 1}, {3, 1, 0}} {
			selection := slices.Clone(ids)
			data, view, err := PreviewHole(t.Context(), tc.data, tc.format, ids)
			if err != nil {
				t.Fatalf("%v: %v", ids, err)
			}
			if !bytes.Equal(tc.data, source) || !slices.Equal(selection, ids) {
				t.Fatal("modified the source or selection")
			}
			if first != nil && !bytes.Equal(first, data) {
				t.Fatal("selection order changed output")
			}
			first = data
			decoded, err := Inspect(t.Context(), data)
			want := Assessment{Triangles: 4, Vertices: 4, EdgeValid: true, EdgeConnectedComponents: 1}
			if err != nil || !reflect.DeepEqual(decoded, view) || view.Assessment != want || view.Binary != tc.binary {
				t.Fatalf("unexpected verified view %+v, %v", view, err)
			}
			checkHoleFaces(t, data, faces, triangle{{}, {0, 8}, {8}})
		}
	}
}

func checkHoleFaces(t *testing.T, data []byte, source []triangle, capFace triangle) {
	t.Helper()
	in, err := Parse(t.Context(), data)
	if err != nil || len(in.facets) != len(source)+1 {
		t.Fatalf("expected one appended triangle: %v", err)
	}
	for i, f := range source {
		if in.facets[i].p != f {
			t.Fatalf("changed record %d: %v", i, in.facets[i].p)
		}
	}
	got := in.facets[len(source)].p
	for range 3 {
		if got == capFace {
			return
		}
		got = triangle{got[1], got[2], got[0]}
	}
	t.Fatalf("appended %v, want %v in cyclic order", got, capFace)
}

func requireHoleRefusal(t *testing.T, faces []triangle, format string, ids []int) Refusal {
	t.Helper()
	input := asciiFixture(faces)
	data, view, err := PreviewHole(t.Context(), input, format, ids)
	var r *Refusal
	if !errors.As(err, &r) || r.Operation != "fill" || r.Cause == "" || r.Explanation == "" || r.Action == "" {
		t.Fatalf("expected actionable fill refusal for %v, got %v", ids, err)
	}
	if data != nil || !reflect.DeepEqual(view, View{}) || !bytes.Equal(input, asciiFixture(faces)) {
		t.Fatal("leaked a result or modified source")
	}
	for _, l := range r.Locations {
		if l.Record < 0 || l.Record >= len(faces) {
			t.Fatalf("invalid source record: %+v", l)
		}
		for _, p := range l.Points {
			if !slices.Contains(faces[l.Record][:], point(p)) {
				t.Fatalf("invented source location: %+v", l)
			}
		}
	}
	return *r
}

func TestPreviewHoleSelectionRequired(t *testing.T) {
	for _, ids := range [][]int{nil, {}, {1, 3}, {0, 1, 3, 2}, {0, 0, 3}, {-1, 1, 3}, {0, 1, 4}, {0, 1, 2}} {
		requireHoleRefusal(t, openHoleTetra(), "", ids)
	}
	// Same coordinates after rotating the first record, but old IDs no longer identify the opening.
	reordered := openHoleTetra()
	f := reordered[0]
	reordered[0] = triangle{f[2], f[0], f[1]}
	requireHoleRefusal(t, reordered, "", []int{0, 1, 3})
}

func TestPreviewHoleTopology(t *testing.T) {
	open := openHoleTetra()
	flipped := slices.Clone(open)
	flipped[0][1], flipped[0][2] = flipped[0][2], flipped[0][1]
	pinched := orientationTetra(point{}, -1, false)
	second := orientationTetra(point{20}, 1, false)
	over := tetra(point{}, point{0, 0, 8}, point{-1}, point{0, -1})
	for _, tc := range []struct {
		name  string
		faces []triangle
	}{
		{"closed", baseTetra()},
		{"four edges", open[:2]},
		{"two openings", slices.Concat(open, second[1:])},
		{"pinch at rim", slices.Concat(open, pinched)},
		{"overincident interior", slices.Concat(open, over)},
		{"winding", flipped},
		{"flat", append(slices.Clone(open), triangle{{}, {1}, {2}})},
		{"duplicate", append(slices.Clone(open), open[0])},
		{"collinear rim", tetra(point{}, point{1}, point{2}, point{0, 0, 1})[1:]},
		{"coplanar overlap", tetra(point{}, point{8}, point{0, 8}, point{1, 1})[1:]},
		{"unrelated crossing", slices.Concat(open, second, orientationTetra(point{20.25, 0.25, 0.25}, 1, false))},
	} {
		t.Run(tc.name, func(t *testing.T) { requireHoleRefusal(t, tc.faces, "", []int{0, 1, 3}) })
	}
	requireHoleRefusal(t, open[:1], "", []int{0, 1, 2})
}

func TestPreviewHoleObstruction(t *testing.T) {
	obstacle := tetra(point{1, 1, -1}, point{1, 1, 1}, point{2, 1, 1}, point{1, 2, 1})
	for _, exp := range []int{-600, 0, 600} {
		faces := slices.Concat(openHoleTetra(), obstacle)
		for i := range faces {
			for j, p := range faces[i] {
				faces[i][j] = scale(p, math.Ldexp(1, exp))
			}
		}
		if _, _, err := PreviewHole(t.Context(), asciiFixture(faces[:3]), "", []int{0, 1, 3}); err != nil {
			t.Fatalf("scale 2^%d: %v", exp, err)
		}
		r := requireHoleRefusal(t, faces, "", []int{0, 1, 3})
		if r.Cause != "cap_contact" || len(r.Locations) != 1 || r.Locations[0].Record < 3 {
			t.Fatalf("scale 2^%d: expected obstructing source face, got %+v", exp, r)
		}
	}
	// The second shell has nonzero volume and a base strictly inside the cap.
	coplanar := tetra(point{1, 1}, point{1, 2}, point{2, 1}, point{1, 1, -1})
	r := requireHoleRefusal(t, slices.Concat(openHoleTetra(), coplanar), "", []int{0, 1, 3})
	if r.Cause != "cap_contact" {
		t.Fatalf("expected coplanar cap overlap, got %v", r)
	}
}

func TestPreviewHoleSignedVolumePerShell(t *testing.T) {
	// The closed shells cancel exactly in aggregate. Keep the inward winding.
	inward := orientationTetra(point{}, 8, true)[1:]
	for _, extra := range [][]triangle{
		orientationTetra(point{20}, 8, false),
		orientationTetra(point{1, 1, 1}, 1, true),
	} {
		faces := slices.Concat(inward, extra)
		data, v, err := PreviewHole(t.Context(), asciiFixture(faces), "", []int{0, 2, 3})
		if err != nil || v.Assessment.EdgeConnectedComponents != 2 {
			t.Fatalf("two clean shells: %+v %v", v.Assessment, err)
		}
		checkHoleFaces(t, data, faces, triangle{{}, {8}, {0, 8}})
	}
	zero := tetra(point{20}, point{28}, point{20, 8}, point{21, 1})
	r := requireHoleRefusal(t, slices.Concat(openHoleTetra(), zero), "", []int{0, 1, 3})
	if r.Cause != "zero_volume" {
		t.Fatalf("missed zero volume on a separate shell: %v", r)
	}
}

func TestPreviewHoleLossyConversion(t *testing.T) {
	for _, faces := range [][]triangle{
		tetra(point{}, point{1.1}, point{0, 1}, point{0, 0, 1})[1:],
		tetra(point{1}, point{1 + 0x1p-25}, point{1, 1}, point{1, 0, 1})[1:],
		slices.Concat(openHoleTetra(), orientationTetra(point{20.1}, 1, false)),
	} {
		data, _, err := PreviewHole(t.Context(), asciiFixture(faces), "", []int{0, 1, 3})
		if err != nil {
			t.Fatal(err)
		}
		checkHoleFaces(t, data, faces, triangle{faces[0][0], faces[1][1], faces[0][1]})
		requireHoleRefusal(t, faces, "binary", []int{0, 1, 3})
	}
}

func TestPreviewHoleNoPartialResults(t *testing.T) {
	input := asciiFixture(openHoleTetra())
	// Cancel at the last checkpoint of an otherwise successful preview,
	// after the encoded candidate and view have already been constructed.
	counter := &cancelDuringWork{Context: t.Context()}
	if _, _, err := PreviewHole(counter, input, "", []int{0, 1, 3}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ctx    context.Context
		data   []byte
		format string
	}{
		{t.Context(), nil, ""},
		{t.Context(), input, "invalid"},
		{cancelAfter(t, 1), input, ""},
		{cancelAfter(t, 100), input, ""},
		{cancelAfter(t, -counter.remaining), input, ""},
	} {
		data, v, err := PreviewHole(tc.ctx, tc.data, tc.format, []int{0, 1, 3})
		if data != nil || !reflect.DeepEqual(v, View{}) || err == nil || (tc.ctx.Err() != nil && !errors.Is(err, context.Canceled)) {
			t.Fatalf("expected no partial result: %d bytes, %+v, %v", len(data), v, err)
		}
	}
}

func TestPreviewHoleEncodedGuards(t *testing.T) {
	full := append(openHoleTetra(), triangle{{}, {0, 8}, {8}})
	plan := Input{facets: toFacets(full), format: asciiSTL}
	before := Assessment{Triangles: 3, Vertices: 4, EdgeConnectedComponents: 1, BoundaryEdges: 3}
	reordered := slices.Clone(full)
	reordered[0], reordered[1] = reordered[1], reordered[0]
	// All of these alternatives have closed edges, including the case of
	// a different but cyclically equivalent last triangle.
	rotated := slices.Clone(full)
	rotated[3] = triangle{{8}, {}, {0, 8}}
	for _, faces := range [][]triangle{reordered, rotated, slices.Concat(full, orientationTetra(point{20}, 1, false))} {
		var b bytes.Buffer
		if err := writeSTL(t.Context(), &b, toFacets(faces), asciiSTL); err != nil {
			t.Fatal(err)
		}
		var r *Refusal
		v, err := plan.verifyHole(t.Context(), b.Bytes(), before)
		if !errors.As(err, &r) || r.Operation != "fill" || !reflect.DeepEqual(v, View{}) {
			t.Fatalf("accepted a different encoded plan: %v, %v", v, err)
		}
	}
	// The fixture stores zero normals even on a geometrically valid candidate.
	v, err := plan.verifyHole(t.Context(), asciiFixture(full), before)
	var r *Refusal
	if !errors.As(err, &r) || r.Operation != "fill" || !reflect.DeepEqual(v, View{}) {
		t.Fatalf("accepted invalid stored normals: %v, %v", v, err)
	}
}
