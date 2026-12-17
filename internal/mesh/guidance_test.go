package mesh

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenBoundaryGuidance(t *testing.T) {
	// After removing the flat record and the reversed duplicate the
	// remaining triangle has an open boundary. Its source ID stays 1.
	a, b, c := testPoint{2, 3, 4}, testPoint{5, 6, 7}, testPoint{8, 0, 1}
	data := asciiFixture([]testFace{{}, {a, b, c}, {c, b, a}})
	ctx := t.Context()
	out, _, err := Preview(ctx, data, "")
	if err == nil || out != nil {
		t.Fatal("expected a refusal without a preview")
	}
	for _, detail := range []string{"boundary", "one face remains on this edge after cleanup", "source face 1", "[2 3 4]", "[5 6 7]", "close"} {
		if !strings.Contains(err.Error(), detail) {
			t.Errorf("missing %q in %q", detail, err)
		}
	}
	in, parseErr := Parse(ctx, data)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	result, ioErr := NewPublisher().RepairFile(in, filepath.Join(t.TempDir(), "out.stl"), "")
	if ioErr != nil || result.Unresolved == nil || result.Unresolved.Error() != err.Error() {
		t.Fatalf("file and preview refusals differ: %+v %v vs %v", result, ioErr, err)
	}
}
