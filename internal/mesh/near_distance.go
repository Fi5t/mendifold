package mesh

import (
	"context"
	"math"
	"math/big"
)

// Compare d² to min(edge²) * 2^-40. A normal squared norm incurs
// two factors of subtraction error, one product and at most two adds.
// Subnormal differences are exact on the float64 lattice. Even three
// underflowed squares add at most three minimum subnormals of error.
// Thus 1e-14 comfortably covers both sides (including min, which
// preserves relative bounds) when both results are finite and normal.
func (s *nearScan) qualifies(ctx context.Context, e edge) (bool, error) {
	i, j := e[0], e[1]
	a, b := s.topo.points[i], s.topo.points[j]
	d := sub(a, b)
	d2 := dot(d, d)
	limit := min(s.vertices[i].scale2, s.vertices[j].scale2) * (nearThreshold * nearThreshold)
	if min(d2, limit) >= 0x1p-1022 && finite(max(d2, limit)) {
		if d2 < limit*(1-1e-14) {
			return true, nil
		}
		if d2 > limit*(1+1e-14) {
			return false, nil
		}
	}
	scale2, err := s.exactScale(ctx, e)
	if err != nil {
		return false, err
	}
	dist := nearSquared(a, b)
	return dist.Lsh(dist, 40).Cmp(scale2) <= 0, nil
}

// Recompute only on an uncertain comparison or for a reported example.
// Cache the exact minimum so repeated queries at a high-valence point
// never rescan its incident edges.
func (s *nearScan) exactScale(ctx context.Context, e edge) (*big.Int, error) {
	var shortest *big.Int
	for _, i := range e {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		v := &s.vertices[i]
		if v.exact == nil {
			for _, j := range v.neighbors {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				d := nearSquared(s.topo.points[i], s.topo.points[j])
				if v.exact == nil || d.Cmp(v.exact) < 0 {
					v.exact = d
				}
			}
		}
		if shortest == nil || v.exact.Cmp(shortest) < 0 {
			shortest = v.exact
		}
	}
	return shortest, nil
}

// All finite binary64 coordinates are integers in units of 2^-1074.
// For normal values restore the implicit leading bit and shift relative
// to the smallest normal exponent. Subnormals already use this unit.
func nearInteger(z *big.Int, x float64) {
	bits := math.Float64bits(x)
	exp := (bits >> 52) & 0x7ff
	mant := bits & ((1 << 52) - 1)
	if exp == 0 {
		z.SetUint64(mant)
	} else {
		z.SetUint64(mant | 1<<52)
		z.Lsh(z, uint(exp-1))
	}
	if x < 0 {
		z.Neg(z)
	}
}

func nearSquared(a, b point) *big.Int {
	total := new(big.Int)
	var x, y big.Int
	for k := range a {
		if a[k] == b[k] {
			continue
		}
		nearInteger(&x, a[k])
		nearInteger(&y, b[k])
		x.Sub(&x, &y)
		total.Add(total, x.Mul(&x, &x))
	}
	return total
}

func nearMeasurements(e edge, a, b point, scale2 *big.Int) NearPair {
	// Squared lattice distances have at most 4200 bits. Carry those
	// plus guard bits through the ratio and root to avoid rounding near
	// a binary64 midpoint (including the zero/subnormal boundary).
	root := func(n *big.Int, den *big.Int) *float64 {
		x := new(big.Float).SetPrec(4352).SetInt(n)
		if den != nil {
			x.Quo(x, new(big.Float).SetInt(den))
		}
		x.Sqrt(x)
		if den == nil {
			x.SetMantExp(x, -1074)
		}
		f, _ := x.Float64()
		if f == 0 || !finite(f) {
			return nil
		}
		return &f
	}
	d2 := nearSquared(a, b)
	return NearPair{IDs: e, Points: [2]point{a, b}, Distance: root(d2, nil), Scale: root(scale2, nil), Ratio: root(d2, scale2)}
}
