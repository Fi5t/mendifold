package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func checkViewComponents(t *testing.T, v View, want []int) {
	t.Helper()
	payload, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		ComponentIDs []int `json:"component_ids"`
	}
	if err := json.Unmarshal(payload, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.ComponentIDs == nil || !slices.Equal(wire.ComponentIDs, want) || len(wire.ComponentIDs) != len(v.Faces) {
		t.Fatalf("component_ids = %#v for %d faces, want %#v", wire.ComponentIDs, len(v.Faces), want)
	}
	count := 0
	for _, id := range want {
		count = max(count, id+1)
	}
	if v.Assessment.EdgeConnectedComponents != count {
		t.Fatalf("assessment reports %d components, want %d", v.Assessment.EdgeConnectedComponents, count)
	}
}

func TestViewComponents(t *testing.T) {
	first := baseTetra()
	far := tetra(point{5}, point{6}, point{5, 1}, point{5, 0, 1})
	touch := tetra(point{}, point{-1}, point{0, -1}, point{0, 0, -1})
	edge := tetra(point{}, point{1}, point{0, -1}, point{0, 0, -1})
	flat := triangle{{}, {1}, {2}}
	reversed := first[0]
	reversed[1], reversed[2] = reversed[2], reversed[1]
	two := []int{0, 0, 0, 0, 1, 1, 1, 1}
	for _, tc := range []struct {
		name     string
		faces    []triangle
		want     []int
		contacts int
	}{
		{"SV1 disjoint", slices.Concat(first, far), two, 0},
		{"SV1 shared vertex", slices.Concat(first, touch), two, 1},
		{"SV1 flat bridge", slices.Concat(first, []triangle{{{-1}, {}, {1}}}, touch), two, 1},
		{"SV2 four-use edge", slices.Concat(first, edge), make([]int, 8), 0},
		{"SV3 reversed duplicate and flat", slices.Concat(first, []triangle{flat, reversed}), make([]int, 5), 0},
		{"SV3 all flat", []triangle{flat, {}}, []int{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := asciiFixture(tc.faces)
			v, err := Inspect(t.Context(), data)
			if err != nil {
				t.Fatal(err)
			}
			checkViewComponents(t, v, tc.want)
			if len(v.Groups.Contact) != tc.contacts || v.Assessment.DisconnectedVertexLinks != tc.contacts {
				t.Fatalf("contacts = %v, want %d", v.Groups.Contact, tc.contacts)
			}
			in, err := Parse(t.Context(), data)
			if err != nil {
				t.Fatal(err)
			}
			if a, err := in.Assess(t.Context()); err != nil || a != v.Assessment {
				t.Fatalf("standalone assessment = %+v, %v, view = %+v", a, err, v.Assessment)
			}
		})
	}
}

func TestViewComponentsInterleaved(t *testing.T) {
	a := tetra(point{5}, point{6}, point{5, 1}, point{5, 0, 1})
	b := baseTetra()
	// The leading flat record introduces b's vertices before a's. Only the
	// first drawable occurrence should determine each component's ID.
	data := binaryFixture([]triangle{{{}, {1}, {2}}, a[0], b[0], b[1], {}, a[1], b[2], a[2], b[3], a[3], b[0]})
	v, err := Inspect(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	checkViewComponents(t, v, []int{0, 1, 1, 0, 1, 0, 1, 0, 1})
	_, _, shells, err := ScanView(t.Context(), data, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(shells) != 2 || !slices.Equal(shells[0].Records, []int{1, 5, 7, 9}) || !slices.Equal(shells[1].Records, []int{2, 3, 6, 8, 10}) {
		t.Fatalf("orientation membership = %+v", shells)
	}
	_, preview, err := Preview(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	checkViewComponents(t, preview, []int{0, 1, 1, 0, 1, 0, 1, 0})
}

func TestViewComponentsCancellation(t *testing.T) {
	fs := toFacets(baseTetra())
	topo := testTopology(t, fs)
	// Each face contributes three edge uses checked during union.
	ctx := cancelAfter(t, len(topo.points)+3*len(fs)+2)
	v, err := topo.view(ctx, Input{facets: fs})
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(v, View{}) {
		t.Fatalf("cancelled view = %+v, error = %v", v, err)
	}
}
