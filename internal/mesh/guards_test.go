package mesh

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestVolumeLimit(t *testing.T) {
	// One integer unit on either side of the limit is well below float64
	// resolution at this magnitude.
	limit := new(big.Int).Lsh(big.NewInt(1), 300)
	base := new(big.Int).Mul(limit, big.NewInt(10000))
	for _, offset := range []int64{-1, 0, 1} {
		delta := new(big.Int).Add(limit, big.NewInt(offset))
		if exceedsVolumeLimit(delta, base) != (offset > 0) {
			t.Errorf("incorrect decision at limit %+d", offset)
		}
	}
	zero := new(big.Int)
	if exceedsVolumeLimit(zero, zero) || !exceedsVolumeLimit(big.NewInt(1), zero) {
		t.Error("zero baseline must permit only zero drift")
	}
}

func testTopology(t *testing.T, faces []facet) topology {
	t.Helper()
	topo, err := newTopology(t.Context(), faces)
	if err != nil {
		t.Fatal(err)
	}
	return topo
}

func toFacets(raw []testFace) []facet {
	fs := make([]facet, len(raw))
	for i, f := range raw {
		fs[i] = facet{p: f, n: normal(f)}
	}
	return fs
}

func TestResidualSplitSafety(t *testing.T) {
	for _, tc := range []struct {
		name   string
		axis   point
		radial [4]point
		reason string
	}{
		{"safe opposite uses", point{}, [4]point{{0, 1, 1}, {0, 1, -1}, {0, -1, 1}, {0, -1, -1}}, ""},
		{"ambiguous pairing", point{}, [4]point{{0, 1}, {0, 0, 1}, {0, -1}, {0, 0, -1}}, "ambiguous"},
		{"binary midpoint collapse", point{1e8, 1e8, 1e8}, [4]point{{0, 16, 16}, {0, 16, -16}, {0, -16, 16}, {0, -16, -16}}, "midpoint"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := tc.axis, add(tc.axis, point{16, 0, 0})
			p := tc.radial
			in := []testFace{{a, b, add(a, p[0])}, {b, a, add(a, p[1])}, {a, b, add(a, p[2])}, {b, a, add(a, p[3])}}
			c := candidate{facets: toFacets(in), source: []int{0, 1, 2, 3}}
			err := splitResidual(t.Context(), &c, testTopology(t, c.facets), make([]bool, len(in)), binarySTL)
			if tc.reason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.reason) {
					t.Fatalf("wanted %s refusal, got %v", tc.reason, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			topo := testTopology(t, c.facets)
			after, err := topo.assess(t.Context(), c.facets, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(c.ledger.Splits) != 2 || c.ledger.Splits[0].Encoded == c.ledger.Splits[1].Encoded ||
				after.Triangles != 8 || after.OverincidentEdges != 0 || after.BoundaryEdges != 8 || after.InconsistentWindingEdges != 0 {
				t.Fatalf("split failed local incidence: %+v", after)
			}
			if _, err := checkContacts(t.Context(), c.facets, c.replacement); err != nil {
				t.Fatal(err)
			}
			// This small retained vertical face clears the original fan.
			// An offset of two millionths creates a crossing within the
			// 0.012 distance budget despite the result's valid local edges.
			obstacle := testFace{{4, .0000015, -.000001}, {12, .0000015, -.000001}, {8, .0000015, .000001}}
			for _, f := range in {
				if forbiddenContact(f, obstacle) {
					t.Fatal("obstacle was already intersecting an input face")
				}
			}
			c.facets = append(c.facets, toFacets([]testFace{obstacle})...)
			if _, err := checkContacts(t.Context(), c.facets, append(c.replacement, false)); err == nil {
				t.Fatal("local contact guard accepted a crossing")
			}
		})
	}
}

func TestResidualSplitFootprint(t *testing.T) {
	for _, tc := range []struct {
		name   string
		count  int
		reason string
	}{
		{"within guards", 17, ""},
		{"too many touched source faces", 18, "touched face count"},
		{"too many residual edges", 20, "residual edge count"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input []testFace
			for j := range tc.count {
				a := point{float64(j) * 32}
				b := add(a, point{16})
				input = append(input,
					testFace{a, b, add(a, point{0, 1, 1})},
					testFace{b, a, add(a, point{0, 1, -1})},
					testFace{a, b, add(a, point{0, -1, 1})},
					testFace{b, a, add(a, point{0, -1, -1})},
				)
			}
			c := candidate{facets: toFacets(input), source: make([]int, len(input))}
			for i := range c.source {
				c.source[i] = i
			}
			err := splitResidual(t.Context(), &c, testTopology(t, c.facets), make([]bool, len(input)), binarySTL)
			if tc.reason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.reason) || len(c.ledger.Splits) != 0 {
					t.Fatalf("wanted a %q refusal before edits, got %v and %d splits", tc.reason, err, len(c.ledger.Splits))
				}
				return
			}
			if err != nil || len(c.ledger.Replacements) != len(input)+4*tc.count {
				t.Fatalf("unexpected count within footprint: %d replacements, %v", len(c.ledger.Replacements), err)
			}
		})
	}
}

func TestSplitDescendantRetainsWinding(t *testing.T) {
	fs := []indexedFace{{0, 1, 2}}
	var ok bool
	fs, ok = splitFace(fs, edge{0, 1}, 3)
	if !ok {
		t.Fatal("first split failed")
	}
	fs, ok = splitFace(fs, edge{0, 2}, 4)
	if !ok {
		t.Fatal("second edge did not find the correct descendant")
	}
	want := []indexedFace{{2, 4, 3}, {4, 0, 3}, {3, 1, 2}}
	if !slices.Equal(fs, want) {
		t.Fatalf("descendants have wrong connectivity or winding: %v", fs)
	}
}

func TestPublicationFailureAfterVerification(t *testing.T) {
	in := toFacets(baseTetra())
	dir := t.TempDir()
	dst := filepath.Join(dir, "out.stl")
	publisher := NewPublisher()
	publisher.Link = func(temp, dest string) error {
		if dest != dst {
			t.Fatalf("unexpected destination %q", dest)
		}
		raw := fileBytes(t, temp)
		if !strings.HasSuffix(string(raw), "endsolid mendifold\n") {
			t.Fatal("candidate was incomplete before publication")
		}
		if err := os.WriteFile(dest, []byte("winner"), 0600); err != nil {
			t.Fatal(err)
		}
		return os.Link(temp, dest)
	}
	_, result, ioErr := publisher.repairFile(in, dst, asciiSTL)
	if result.After != nil || result.Unresolved != nil || result.Warning != "" || !errors.Is(ioErr, os.ErrExist) || string(fileBytes(t, dst)) != "winner" {
		t.Fatalf("publication failure changed destination or result: %+v %v", result, ioErr)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary candidate leaked: %v (%v)", entries, err)
	}
}

type testPoint = [3]float64
type testFace = [3]testPoint

func tetra(a, b, c, d testPoint) []testFace {
	return []testFace{{a, c, b}, {a, b, d}, {b, c, d}, {c, a, d}}
}

func baseTetra() []testFace {
	return tetra(testPoint{}, testPoint{1, 0, 0}, testPoint{0, 1, 0}, testPoint{0, 0, 1})
}

func asciiFixture(faces []testFace) []byte {
	var b strings.Builder
	b.WriteString("solid mesh\r\n")
	for _, f := range faces {
		b.WriteString("facet normal 0 0 0\r\nouter loop\r\n")
		for _, p := range f {
			fmt.Fprintf(&b, "vertex %.17e %.17e %.17e\r\n", p[0], p[1], p[2])
		}
		b.WriteString("endloop\r\nendfacet\r\n")
	}
	b.WriteString("endsolid mesh\r\n")
	return []byte(b.String())
}

func binaryFixture(faces []testFace) []byte {
	b := make([]byte, 84+50*len(faces))
	copy(b, "solid misleading header")
	binary.LittleEndian.PutUint32(b[80:], uint32(len(faces)))
	for i, f := range faces {
		for j, p := range f {
			for k, v := range p {
				binary.LittleEndian.PutUint32(b[84+i*50+12+j*12+k*4:], math.Float32bits(float32(v)))
			}
		}
	}
	return b
}

func fileBytes(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
