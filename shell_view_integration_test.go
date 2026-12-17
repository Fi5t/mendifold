package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Fi5t/mendifold/internal/mesh"
)

// Decode only the bridge fields needed to pair each drawable triangle with
// its component. Point indices can change between snapshots.
func checkShellView(t *testing.T, doc any, faces []solidFacet, ids []int, components int, contacts ...solidPoint) string {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		ID   string `json:"id"`
		Mesh struct {
			Points []solidPoint `json:"points"`
			Faces  []struct {
				IDs []int `json:"ids"`
			} `json:"faces"`
			ComponentIDs []int `json:"component_ids"`
			Assessment   struct {
				Components int `json:"edge_connected_components"`
			} `json:"assessment"`
			Groups struct {
				Contact []struct {
					IDs []int `json:"ids"`
				} `json:"contact"`
			} `json:"groups"`
		} `json:"mesh"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	m := wire.Mesh
	if m.ComponentIDs == nil || !slices.Equal(m.ComponentIDs, ids) {
		t.Errorf("component_ids = %#v, want %#v", m.ComponentIDs, ids)
	}
	if m.Assessment.Components != components {
		t.Errorf("edge_connected_components = %d, want %d", m.Assessment.Components, components)
	}
	if m.Faces == nil || len(m.Faces) != len(faces) || len(m.Faces) != len(m.ComponentIDs) {
		t.Fatalf("got %d faces and %d IDs, want %d of each", len(m.Faces), len(m.ComponentIDs), len(faces))
	}
	if len(m.Groups.Contact) != len(contacts) {
		t.Fatalf("got %d vertex contacts, want %v", len(m.Groups.Contact), contacts)
	}
	for i, contact := range m.Groups.Contact {
		want := slices.Index(m.Points, contacts[i])
		if want < 0 || !slices.Equal(contact.IDs, []int{want}) {
			t.Errorf("contact %d references %v, want vertex at %v", i, contact.IDs, contacts[i])
		}
	}
	for i, face := range m.Faces {
		if len(face.IDs) != 3 {
			t.Fatalf("face %d has invalid point IDs %v", i, face.IDs)
		}
		for j, p := range face.IDs {
			if p < 0 || p >= len(m.Points) || m.Points[p] != faces[i][j] {
				t.Fatalf("face %d vertex %d references point %d, want %v in %v", i, j, p, faces[i][j], m.Points)
			}
		}
	}
	return wire.ID
}

func TestDesktopShellViewImport(t *testing.T) {
	a := solidTetra(solidPoint{}, 2, false)
	b := solidTetra(solidPoint{10, 0, 0}, 2, false)
	disjoint := []solidFacet{b[0], a[0], b[1], a[1], b[2], a[2], b[3], a[3]}
	t.Run("vertex only", func(t *testing.T) {
		shared := solidPoint{2, 0, 0}
		vertex := append(a, solidTetra(shared, 2, false)...)
		doc := scanImport(t, NewApp(), "import", solidSTL(vertex))
		checkShellView(t, doc, vertex, []int{0, 0, 0, 0, 1, 1, 1, 1}, 2, shared)
	})
	// Extending in the negative directions shares just the full X edge.
	edge := append(a, solidTetra(solidPoint{2, 0, 0}, -2, false)...)
	flat := solidFacet{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}}
	reversed := solidFacet{a[0][2], a[0][1], a[0][0]}
	open := solidFacet{{5, 0, 0}, {6, 0, 0}, {5, 1, 0}}
	for _, tc := range []struct {
		name       string
		records    []solidFacet
		drawable   []solidFacet
		ids        []int
		components int
	}{
		{"disjoint", disjoint, disjoint, []int{0, 1, 0, 1, 0, 1, 0, 1}, 2},
		{"interleaved open shells", []solidFacet{flat, b[0], a[0], flat, b[1], open, a[1]},
			[]solidFacet{b[0], a[0], b[1], open, a[1]}, []int{0, 1, 0, 2, 1}, 3},
		{"four uses of one edge", edge, edge, []int{0, 0, 0, 0, 0, 0, 0, 0}, 1},
		{"duplicate and flat", append(a, flat, reversed), append(a, reversed), []int{0, 0, 0, 0, 0}, 1},
		{"all flat", []solidFacet{flat}, nil, []int{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := scanImport(t, NewApp(), "import", solidSTL(tc.records))
			checkShellView(t, doc, tc.drawable, tc.ids, tc.components)
		})
	}
}

func TestDesktopShellViewPreviewAndSave(t *testing.T) {
	a := solidTetra(solidPoint{}, 2, false)
	b := solidTetra(solidPoint{10, 0, 0}, 2, false)
	flat := solidFacet{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}}
	reversed := solidFacet{b[0][2], b[0][1], b[0][0]}
	// The first record mentions A, but B is the first drawable shell.
	// Removing B's duplicate shifts the IDs of the remaining six faces.
	records := []solidFacet{flat, b[0], a[0], reversed, b[1], flat, a[1], b[2], a[2], b[3], a[3]}
	drawable := []solidFacet{b[0], a[0], reversed, b[1], a[1], b[2], a[2], b[3], a[3]}
	clean := []solidFacet{b[0], a[0], b[1], a[1], b[2], a[2], b[3], a[3]}
	cleanIDs := []int{0, 1, 0, 1, 0, 1, 0, 1}

	path := filepath.Join(t.TempDir(), "source.stl")
	original := []byte(solidSTL(records))
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	app := NewApp()
	app.chooseInput = func() (string, error) { return path, nil }
	source, err := app.Open("open")
	if err != nil {
		t.Fatal(err)
	}
	sourceID := checkShellView(t, source, drawable, []int{0, 1, 0, 0, 1, 0, 1, 0, 1}, 2)
	preview := scanPreview(t, app, "preview", sourceID)
	candidateID := checkShellView(t, preview, clean, cleanIDs, 2)
	saved := scanSave(t, app, candidateID)

	// Serialize the complete, already clean fixture as the byte reference.
	want, _, err := mesh.Preview(t.Context(), []byte(solidSTL(clean)), "binary")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, want) {
		t.Error("saved bytes differ from the full two-shell candidate")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, original) {
		t.Error("save changed the source STL")
	}
	reopened := scanImport(t, NewApp(), "reimport", string(saved))
	checkShellView(t, reopened, clean, cleanIDs, 2)
}
