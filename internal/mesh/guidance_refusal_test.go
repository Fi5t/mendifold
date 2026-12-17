package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func guidanceErrors(t *testing.T, faces []testFace, format string) []error {
	t.Helper()
	data := asciiFixture(faces)
	in, err := Parse(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	out, _, previewErr := Preview(t.Context(), data, format)
	path := filepath.Join(t.TempDir(), "out.stl")
	r, ioErr := NewPublisher().RepairFile(in, path, format)
	if ioErr != nil || out != nil || previewErr == nil || r.Unresolved == nil || r.Unresolved.Error() != previewErr.Error() {
		t.Fatalf("expected matching refusals, got %v and %+v (%v)", previewErr, r, ioErr)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected output: %v", err)
	}
	return []error{previewErr, r.Unresolved}
}

func requireGuidance(t *testing.T, err error, operation, cause string, want []Location, details ...string) {
	t.Helper()
	var r *Refusal
	if !errors.As(err, &r) || r.Action == "" || r.Explanation == "" || !reflect.DeepEqual(r.Locations, want) {
		t.Fatalf("want typed %s refusal with locations %v, got %#v", cause, want, err)
	}
	b, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{`"operation":"` + operation + `"`, `"cause":"` + cause + `"`, `"explanation":`, `"action":`, `"locations":[`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("want %s in refusal %s for %v", s, b, err)
			break
		}
	}
	for _, s := range details {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("want %q in %v", s, err)
		}
	}
}

func TestSourceGuidance(t *testing.T) {
	t.Run("isolated opening", func(t *testing.T) {
		faces := append(baseTetra(), testFace{}, testFace{{20, 3, 4}, {21, 3, 4}, {20, 4, 4}})
		for _, err := range guidanceErrors(t, faces, "") {
			requireGuidance(t, err, "orient", "open_boundary", []Location{{"edge", 5, [][]float64{{20, 3, 4}, {21, 3, 4}}}}, "source face 5", "[20 3 4]", "[21 3 4]", "close")
		}
	})
	t.Run("binary collision", func(t *testing.T) {
		faces := append(baseTetra(), tetra(point{1 + 1e-10}, point{2}, point{2, 1}, point{2, 0, 1})...)
		for _, err := range guidanceErrors(t, faces, "binary") {
			requireGuidance(t, err, "convert", "vertex_merge", []Location{{"point", 0, [][]float64{{1, 0, 0}}}, {"point", 4, [][]float64{{1.0000000001, 0, 0}}}}, "[1 0 0]", "[1.0000000001 0 0]", "original")
		}
	})
	t.Run("no surface", func(t *testing.T) {
		for _, err := range guidanceErrors(t, []testFace{{}}, "") {
			requireGuidance(t, err, "cleanup", "no_surface", []Location{}, "no positive-area facets remain", "location", "Restore")
		}
	})
	t.Run("aggregate drift", func(t *testing.T) {
		faces := tetra(point{1}, point{1 + 1e-6}, point{1, 1}, point{1, 0, 1})
		for _, err := range guidanceErrors(t, faces, "binary") {
			requireGuidance(t, err, "convert", "measure_drift", []Location{}, "0.01%", "location", "original")
		}
	})
}

func TestOtherGuardGuidance(t *testing.T) {
	t.Run("collapse before contact checks", func(t *testing.T) {
		faces := tetra(point{1}, point{1 + 1e-10}, point{1, 1}, point{1, 0, 1})
		for _, err := range guidanceErrors(t, faces, "binary") {
			requireGuidance(t, err, "convert", "vertex_merge", []Location{{"point", 0, [][]float64{{1, 0, 0}}}, {"point", 0, [][]float64{{1.0000000001, 0, 0}}}}, "serialized candidate failed", "original")
		}
	})
	t.Run("ambiguous patch", func(t *testing.T) {
		faces := append(baseTetra(), tetra(point{}, point{1}, point{0, -1}, point{0, 0, -1})...)
		for _, err := range guidanceErrors(t, faces, "") {
			requireGuidance(t, err, "discard", "patch_ownership", []Location{{"edge", 0, [][]float64{{0, 0, 0}, {1, 0, 0}}}}, "ambiguous", "ownership")
		}
	})
	t.Run("ambiguous pairing", func(t *testing.T) {
		a, b := point{}, point{16}
		faces := []testFace{{a, b, {0, 1}}, {b, a, {0, 0, 1}}, {a, b, {0, -1}}, {b, a, {0, 0, -1}}}
		c := candidate{facets: toFacets(faces), source: []int{0, 1, 2, 3}}
		err := splitResidual(t.Context(), &c, testTopology(t, c.facets), make([]bool, len(faces)), binarySTL)
		requireGuidance(t, err, "split", "ambiguous_pairing", []Location{{"edge", 0, [][]float64{{0, 0, 0}, {16, 0, 0}}}}, "ambiguous", "1e-12")
	})
}

func TestOperationalErrorsHaveNoGuidance(t *testing.T) {
	data := asciiFixture(baseTetra()[:1])
	in, err := Parse(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	var r *Refusal
	if _, _, err := Preview(cancelAfter(t, 1), data, ""); !errors.Is(err, context.Canceled) || errors.As(err, &r) {
		t.Fatalf("cancel: %v", err)
	}
	if res, err := NewPublisher().RepairFile(in, t.TempDir(), ""); err == nil || errors.As(err, &r) || res.Unresolved != nil {
		t.Fatalf("destination: %v %+v", err, res)
	}
}
