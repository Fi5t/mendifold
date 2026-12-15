package mesh

import (
	"bytes"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"testing"
)

// Compute the determinant by expanding all three vertex terms. This oracle
// never forms rounded edge vectors or calls the production cross product.
func checkFacetDirection(t *testing.T, p triangle, got point) {
	t.Helper()
	var want point
	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		x := new(big.Rat)
		for a := range 3 {
			b := (a + 1) % 3
			product := func(j, k int) *big.Rat {
				return new(big.Rat).Mul(new(big.Rat).SetFloat64(p[a][j]), new(big.Rat).SetFloat64(p[b][k]))
			}
			x.Add(x, product(j, k))
			x.Sub(x, product(k, j))
		}
		want[i], _ = x.Float64()
	}
	length := math.Sqrt(want[0]*want[0] + want[1]*want[1] + want[2]*want[2])
	for i := range want {
		want[i] /= length
		if !(math.Abs(got[i]-want[i]) < 1e-12) {
			t.Errorf("component %d of %v for %v differs from exact direction %g", i, got, p, want[i])
		}
	}
}

func TestIllConditionedNormal(t *testing.T) {
	p := triangle{{}, {536870921, 536870919, 0}, {536870919, 536870917, 0x1p-29}}
	for range 3 {
		checkFacetDirection(t, p, normal(p))
		q := triangle{p[0], p[2], p[1]}
		checkFacetDirection(t, q, normal(q))
		for i, v := range p {
			p[i] = point{v[1], v[2], v[0]}
		}
	}
	// B and C are exactly tangent. Offsetting B in Z changes the
	// exact dot product by -4 times the offset.
	for _, dz := range []float64{-1e-15, 0, 1e-15} {
		stored := p[1]
		stored[2] = dz
		if normalMatches(p, stored) != (dz < 0) {
			t.Errorf("incorrect sign for stored normal %v", stored)
		}
	}
}

func TestIllConditionedPreviewAndPublish(t *testing.T) {
	points := []string{"0 0 0", "536870921 536870919 0", "536870919 536870917 0.00000000186264514923095703125", "0 0 100"}
	var b bytes.Buffer
	fmt.Fprintln(&b, "solid test")
	for _, ids := range [][3]int{{0, 1, 2}, {0, 3, 1}, {0, 2, 3}, {1, 3, 2}} {
		fmt.Fprintln(&b, "facet normal 0 0 -1\nouter loop")
		for _, i := range ids {
			fmt.Fprintln(&b, "vertex", points[i])
		}
		fmt.Fprintln(&b, "endloop\nendfacet")
	}
	fmt.Fprintln(&b, "endsolid test")
	input, err := Inspect(t.Context(), b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if n := input.Assessment.StoredNormalMismatches; n != 3 {
		t.Errorf("source mismatches %d, want 3", n)
	}
	data, v, err := Preview(t.Context(), b.Bytes(), "")
	if err != nil {
		t.Fatal(err)
	}
	if n := v.Assessment.StoredNormalMismatches; n != 0 {
		t.Errorf("preview mismatches %d, want 0", n)
	}
	path := filepath.Join(t.TempDir(), "output.stl")
	if _, err := NewPublisher().Publish(path, data); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, saved) {
		t.Fatalf("preview did not round-trip: %v", err)
	}
	fs, _, err := parseSTL(t.Context(), saved)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range fs {
		checkFacetDirection(t, f.p, f.n)
		checkFacetDirection(t, f.p, point(v.Faces[i].Normal))
	}
	// A positive Z normal was accepted by the old fast path on ABC.
	start := bytes.Index(data, []byte("facet normal "))
	end := start + bytes.IndexByte(data[start:], '\n')
	bad := bytes.Replace(data, data[start:end], []byte("facet normal 0 0 1"), 1)
	if _, err := NewPublisher().Publish(path+".bad", bad); err == nil {
		t.Error("published reversed normal")
	}
	if _, err := os.Stat(path + ".bad"); !os.IsNotExist(err) {
		t.Errorf("invalid output exists: %v", err)
	}
}
