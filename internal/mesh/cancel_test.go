package mesh

import (
	"context"
	"errors"
	"io"
	"testing"
)

// Cancel synchronously at a checkpoint to avoid timing-sensitive sleeps.
type cancelDuringWork struct {
	context.Context
	cancel    context.CancelFunc
	remaining int
}

func (c *cancelDuringWork) Err() error {
	c.remaining--
	if c.remaining == 0 {
		c.cancel()
	}
	return c.Context.Err()
}

func cancelAfter(t *testing.T, n int) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	return &cancelDuringWork{ctx, cancel, n}
}

func TestCancelDuringWork(t *testing.T) {
	var faces []testFace
	for i := range 1024 {
		x := float64(i * 2)
		faces = append(faces, tetra(testPoint{x}, testPoint{x + 1}, testPoint{x, 1}, testPoint{x, 0, 1})...)
	}
	for _, data := range [][]byte{asciiFixture(faces), binaryFixture(faces)} {
		if v, err := Inspect(cancelAfter(t, 6), data); !errors.Is(err, context.Canceled) || v.Count != 0 {
			t.Errorf("inspect: got count %d, err %v", v.Count, err)
		}
		if b, v, err := Preview(cancelAfter(t, 20), data, ""); !errors.Is(err, context.Canceled) || b != nil || v.Count != 0 {
			t.Errorf("preview: got %d bytes, count %d, err %v", len(b), v.Count, err)
		}
	}
}

func TestCancellationInsideEnginePhases(t *testing.T) {
	var faces []testFace
	for i := range 256 {
		x := float64(i * 2)
		faces = append(faces, tetra(testPoint{x}, testPoint{x + 1}, testPoint{x, 1}, testPoint{x, 0, 1})...)
	}
	fs := toFacets(faces)
	topo := testTopology(t, fs)
	c, err := prepareRepair(t.Context(), fs, binarySTL)
	if err != nil {
		t.Fatal(err)
	}
	// Start each phase with a fresh live context. Any missing check in
	// a long-running loop would allow that phase to finish successfully.
	for _, tc := range []struct {
		name string
		run  func(context.Context) error
	}{
		{"topology", func(ctx context.Context) error { _, err := newTopology(ctx, fs); return err }},
		{"links", func(ctx context.Context) error { _, err := topo.pinches(ctx); return err }},
		{"orientation", func(ctx context.Context) error { return orient(ctx, &c, topo) }},
		{"patches", func(ctx context.Context) error { _, err := discardPatches(ctx, &c, topo); return err }},
		{"residual", func(ctx context.Context) error { return splitResidual(ctx, &c, topo, make([]bool, len(fs)), binarySTL) }},
		{"serialization", func(ctx context.Context) error { return writeSTL(ctx, io.Discard, fs, binarySTL) }},
		{"provenance", func(ctx context.Context) error { return validateCandidate(ctx, fs, &c, fs, topo, binarySTL) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(cancelAfter(t, 50)); !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation during %s, got %v", tc.name, err)
			}
		})
	}
}

func TestCancelDuringContactTraversal(t *testing.T) {
	// All four bounds overlap. Cancellation must interrupt the pair traversal
	// after an exact contact test has run, without reporting a false conflict.
	faces := toFacets(baseTetra())
	pairs, err := checkContacts(cancelAfter(t, 14), faces, []bool{true, true, true, true})
	if !errors.Is(err, context.Canceled) || pairs == 0 || pairs >= 6 {
		t.Fatalf("expected interrupted traversal, got %d pairs, %v", pairs, err)
	}
}
