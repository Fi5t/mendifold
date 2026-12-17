package mesh

import (
	"errors"
	"testing"
)

// Disconnected unit right triangles at decreasing x. Short spacings
// make three separate clusters of corresponding corners.
func BenchmarkNearVertices(b *testing.B) {
	for _, tc := range []struct {
		name      string
		n         int
		spacing   float64
		pairs     uint64
		exhausted bool
	}{
		{"Sparse", 20000, 4, 0, false},
		{"Dense", 800, 0x1p-31, 3 * 800 * 799 / 2, false},
		{"Limit", 1600, 0x1p-31, 0, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			in := nearCloud(tc.n, tc.spacing)
			b.ReportAllocs()
			for b.Loop() {
				p, err := in.NearVertices(b.Context())
				if tc.exhausted {
					if !errors.Is(err, errNearWorkLimit) {
						b.Fatalf("limit: %v", err)
					}
				} else if err != nil || p.Pairs != tc.pairs {
					b.Fatalf("pairs %d, error %v", p.Pairs, err)
				}
			}
		})
	}
}
