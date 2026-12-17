package mesh

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInspectView(t *testing.T) {
	// Two faces share an edge with the same winding. A third only
	// touches vertex 0. Both flat records still participate in identity.
	a, b, c, d := testPoint{}, testPoint{1}, testPoint{0, 1}, testPoint{0, 0, 1}
	fs := []testFace{{a, b, c}, {a, b, d}, {a, {-1}, {0, -1}}, {a, a, b}, {b, a, a}}
	v, err := Inspect(t.Context(), asciiFixture(fs))
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{
        "points":[[0,0,0],[1,0,0],[0,1,0],[0,0,1],[-1,0,0],[0,-1,0]],
        "faces":[{"ids":[0,1,2],"normal":[0,0,1]},{"ids":[0,1,3],"normal":[0,-1,0]},{"ids":[0,4,5],"normal":[0,0,1]}],
        "component_ids":[0,0,1],"flat_records":[3,4],
        "count":5,"binary":false,
        "groups":{"multi":[],"open":[{"ids":[1,2],"uses":1},{"ids":[2,0],"uses":1},{"ids":[1,3],"uses":1},{"ids":[3,0],"uses":1},{"ids":[0,4],"uses":1},{"ids":[4,5],"uses":1},{"ids":[5,0],"uses":1}],
          "winding":[{"ids":[0,1],"uses":2}],"duplicate":[{"ids":[1,0,0]}],
          "flat":[{"ids":[0,0,1]},{"ids":[1,0,0]}],"contact":[{"ids":[0]}]},
        "assessment":{"edge_valid":false,"triangles":5,"vertices":6,"boundary_edges":7,"overincident_edges":0,
           "inconsistent_winding_edges":1,"duplicate_faces":1,"degenerate_faces":2,"disconnected_vertex_links":1,
           "edge_connected_components":2,"stored_normal_mismatches":3}
    }`
	var actual, expected any
	if err := json.Unmarshal(got, &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("unexpected view: %s", got)
	}
}

func TestViewGroupsAndOrdering(t *testing.T) {
	fs := baseTetra()
	fs = append(fs, fs[0])
	input := binaryFixture(fs)
	v, err := Inspect(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Binary || len(v.Groups.Multi) != 3 || len(v.Groups.Duplicate) != 1 || v.Assessment.OverincidentEdges != 3 || v.Assessment.DuplicateFaces != 1 {
		t.Fatalf("wrong multiple-use groups: %+v", v)
	}
	for i, ids := range [][]int{{0, 1}, {1, 2}, {2, 0}} {
		if d := v.Groups.Multi[i]; d.Uses != 3 || !reflect.DeepEqual(ids, d.IDs) {
			t.Fatalf("edge %d = %+v", i, d)
		}
	}
	for range 4 {
		next, err := Inspect(t.Context(), input)
		if err != nil || !reflect.DeepEqual(v, next) {
			t.Fatalf("nondeterministic inspect: %+v %v", next, err)
		}
	}
	flat, err := Inspect(t.Context(), binaryFixture([]testFace{{}}))
	if err != nil || flat.Faces == nil || len(flat.Faces) != 0 || flat.Count != 1 || len(flat.Groups.Flat) != 1 {
		t.Fatalf("flat: %+v %v", flat, err)
	}
}

func TestPreviewReflectsVerifiedBytes(t *testing.T) {
	fs := baseTetra()
	fs[0][0], fs[0][1] = fs[0][1], fs[0][0]
	fs = append(fs, fs[0], testFace{})
	for _, tc := range []struct {
		data   []byte
		format string
		binary bool
	}{{binaryFixture(fs), "", true}, {asciiFixture(fs), "", false}, {binaryFixture(fs), "ascii", false}, {asciiFixture(fs), "binary", true},
		{asciiFixture(tetra(testPoint{}, testPoint{1.1}, testPoint{0, 1}, testPoint{0, 0, 1})), "binary", true}} {
		source := bytes.Clone(tc.data)
		out, view, err := Preview(t.Context(), tc.data, tc.format)
		if err != nil {
			t.Fatal(err)
		}
		inspected, err := Inspect(t.Context(), out)
		if err != nil || !reflect.DeepEqual(view, inspected) || view.Binary != tc.binary || !view.Assessment.EdgeValid || view.Count != 4 || view.Assessment.StoredNormalMismatches != 0 {
			t.Fatalf("preview %+v differs from verified bytes: %+v %v", view, inspected, err)
		}
		if !bytes.Equal(tc.data, source) {
			t.Fatal("mutated source")
		}
		dir := t.TempDir()
		path := filepath.Join(dir, "preview.stl")
		if _, err := NewPublisher().Publish(path, out); err != nil {
			t.Fatal(err)
		}
		if _, err := NewPublisher().Publish(path, []byte("other")); err == nil || !bytes.Equal(fileBytes(t, path), out) {
			t.Fatal("overwrote preview")
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("temporary leak: %v %v", entries, err)
		}
	}
}

func TestPreviewRefusesLossyConversion(t *testing.T) {
	// After rounding, two otherwise valid disjoint shells share a vertex.
	// Edge counts alone would let this pass.
	separate := append(baseTetra(), tetra(testPoint{1 + 1e-10}, testPoint{2}, testPoint{2, 1}, testPoint{2, 0, 1})...)
	displaced := tetra(testPoint{1e8}, testPoint{1e8 + 17}, testPoint{1e8, 1}, testPoint{1e8, 0, 1})
	thin := tetra(testPoint{1}, testPoint{1 + 1e-6}, testPoint{1, 1}, testPoint{1, 0, 1})
	for _, fs := range [][]testFace{separate, displaced, thin} {
		if v, err := Inspect(t.Context(), binaryFixture(fs)); err != nil || !v.Assessment.EdgeValid {
			t.Fatalf("bad test input %+v %v", v, err)
		}
	}
	for _, tc := range []struct {
		data           []byte
		format, reason string
	}{
		{asciiFixture(separate), "binary", "merged distinct vertices"},
		{asciiFixture(displaced), "binary", "displacement"},
		{asciiFixture(thin), "binary", "oriented-volume preservation"},
		{asciiFixture(baseTetra()), "other", "unknown format"},
		{nil, "", "malformed STL"},
		{binaryFixture(baseTetra()[:1]), "", "boundary"},
	} {
		data, v, err := Preview(t.Context(), tc.data, tc.format)
		if err == nil || !strings.Contains(err.Error(), tc.reason) || data != nil || !reflect.DeepEqual(v, View{}) {
			t.Errorf("want %q without a preview, got %d bytes, %+v, %v", tc.reason, len(data), v, err)
		}
	}
}

func TestPublishRejectsInvalidBytes(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("corrupt"), binaryFixture(baseTetra()), binaryFixture(baseTetra()[:1])} {
		dir := t.TempDir()
		if _, err := NewPublisher().Publish(filepath.Join(dir, "output.stl"), data); err == nil {
			t.Fatal("published unverified STL")
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Fatalf("files left: %v %v", entries, err)
		}
	}
}

func TestCanceledBeforeDecode(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Inspect(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("inspect: %v", err)
	}
	if data, _, err := Preview(ctx, nil, ""); !errors.Is(err, context.Canceled) || data != nil {
		t.Fatalf("preview: %v", err)
	}
}
