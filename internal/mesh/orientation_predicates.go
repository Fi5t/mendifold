package mesh

import (
	"cmp"
	"context"
	"math"
	"math/big"
	"math/bits"
)

func (in Input) shellVolumeSign(ctx context.Context, records []int) (int, error) {
	lattice := scanLattice{bottom: 1024, top: -1074}
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		lattice.include(in.facets[record].p)
	}
	origin := in.facets[records[0]].p[0]
	width := lattice.top - lattice.bottom
	// Each determinant is six triple products of differences. Bound the
	// absolute sum as well as every term before using signed 128-bit arithmetic.
	if width <= scanLatticeBits && 3*(width+1)+3+bits.Len(uint(len(records))) <= 127 {
		o := lattice.encode(triangle{origin})[0]
		var sum latticeInt
		for _, record := range records {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			f := lattice.encode(in.facets[record].p)
			sum = sum.add(latticeDot(f[1].sub(o).cross(f[2].sub(o)), f[0].sub(o)))
		}
		return sum.sign(), ctx.Err()
	}

	// Every finite binary64 coordinate is an integer times 2^-1074.
	// On a narrow lattice we also know the tighter common exponent.
	bottom := -1074
	if width <= scanLatticeBits {
		bottom = lattice.bottom
	}
	o := orientationIntegerPoint(origin, bottom)
	var sum big.Int
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		f := in.facets[record].p
		a := exactSub(orientationIntegerPoint(f[0], bottom), o)
		b := exactSub(orientationIntegerPoint(f[1], bottom), o)
		c := exactSub(orientationIntegerPoint(f[2], bottom), o)
		sum.Add(&sum, exactDot(exactCross(b, c), a))
	}
	return sum.Sign(), ctx.Err()
}

// orientationIntegerPoint encodes a point in units of 2^bottom.
// The caller establishes that every coordinate is a multiple of that unit.
func orientationIntegerPoint(p point, bottom int) (out exactPoint) {
	for i, x := range p {
		b := math.Float64bits(x)
		mantissa := b & (1<<52 - 1)
		exp := int(b>>52&0x7ff) - 1075
		if exp == -1075 {
			exp++ // Subnormal, including zero.
		} else {
			mantissa |= 1 << 52
		}
		n := new(big.Int).SetUint64(mantissa)
		if exp >= bottom {
			n.Lsh(n, uint(exp-bottom))
		} else {
			n.Rsh(n, uint(bottom-exp))
		}
		if b>>63 != 0 {
			n.Neg(n)
		}
		out[i] = n
	}
	return out
}

type orientationRayHit int

const (
	rayBehind  orientationRayHit = -1
	rayMiss    orientationRayHit = 0
	rayAhead   orientationRayHit = 1
	rayAtStart orientationRayHit = 2
)

// orientationRayCrossing counts a crossing of the axis-parallel line through
// p after an infinitesimal shift in its transverse plane. Moving by
// (epsilon, epsilon²) assigns an edge or vertex hit to the projected
// triangles that can actually be crossed by a nearby generic line. Parallel
// faces miss that line. The caller has already ruled out surface contact at p,
// so the infinitesimal shift leaves the starting point on the same side.
func orientationRayCrossing(p point, face triangle, axis int) orientationRayHit {
	lattice := scanLattice{bottom: 1024, top: -1074}
	lattice.include(face)
	lattice.include(triangle{p})
	if lattice.top-lattice.bottom > scanLatticeBits {
		return exactOrientationRayCrossing(p, face, axis)
	}
	f := lattice.encode(face)
	q := lattice.encode(triangle{p})[0]
	n := f[1].sub(f[0]).cross(f[2].sub(f[0]))
	winding := n[axis].sign()
	if winding == 0 {
		return rayMiss
	}
	u, v := (axis+1)%3, (axis+2)%3
	for i, a := range f {
		d, w := f[(i+1)%3].sub(a), q.sub(a)
		side := latticeProduct(d[u], w[v]).sub(latticeProduct(d[v], w[u])).sign()
		if perturbedOrientationSide(side, cmp.Compare(d[u], 0), cmp.Compare(d[v], 0)) != winding {
			return rayMiss
		}
	}
	return classifyOrientationRayHit(winding, latticeDot(n, q.sub(f[0])).sign())
}

func exactOrientationRayCrossing(p point, face triangle, axis int) orientationRayHit {
	f, q, _ := exactCoordinates(face, triangle{p})
	n := exactCross(exactSub(f[1], f[0]), exactSub(f[2], f[0]))
	winding := n[axis].Sign()
	if winding == 0 {
		return rayMiss
	}
	u, v := (axis+1)%3, (axis+2)%3
	for i, a := range f {
		d, w := exactSub(f[(i+1)%3], a), exactSub(q[0], a)
		var side, term big.Int
		side.Mul(d[u], w[v]).Sub(&side, term.Mul(d[v], w[u]))
		if perturbedOrientationSide(side.Sign(), d[u].Sign(), d[v].Sign()) != winding {
			return rayMiss
		}
	}
	return classifyOrientationRayHit(winding, exactDot(n, exactSub(q[0], f[0])).Sign())
}

func perturbedOrientationSide(side, du, dv int) int {
	// cross(d, w + (epsilon, epsilon²)) = side - dv*epsilon + du*epsilon².
	if side != 0 {
		return side
	}
	if dv != 0 {
		return -dv
	}
	return du
}

func classifyOrientationRayHit(winding, side int) orientationRayHit {
	if side == 0 {
		return rayAtStart
	}
	return orientationRayHit(-winding * side)
}
