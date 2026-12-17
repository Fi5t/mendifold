package mesh

import (
	"math"
	"math/bits"
	"slices"
)

const scanLatticeBits = 40

// A distant outlier can rule out a common lattice for the model while
// most candidate pairs still fit. Prove the same bound locally before
// falling back to arbitrary precision.
func mixedScaleContact(a, b triangle) bool {
	l := scanLattice{bottom: 1024, top: -1074}
	l.include(a)
	l.include(b)
	if l.top-l.bottom <= scanLatticeBits {
		return latticeForbiddenContact(l.encode(a), l.encode(b))
	}
	return forbiddenContact(a, b)
}

// scanLattice tracks the bit positions needed to express every coordinate as
// an integer times the same power of two. A range of at most 40 bits gives
// coordinates of magnitude < 2^40 and differences of magnitude < 2^41.
// A 3D orientation determinant has six triple products, so its magnitude is
// < 6*2^123 < 2^126. All cross products and determinants fit in signed 128 bits.
type scanLattice struct {
	bottom, top int
}

func (l *scanLattice) include(t triangle) {
	// Volume verification needs the lowest bit even beyond the fast path.
	for _, p := range t {
		for _, x := range p {
			b := math.Float64bits(x)
			mantissa := b & (1<<52 - 1)
			exponent := int(b>>52&0x7ff) - 1075
			if exponent == -1075 {
				if mantissa == 0 {
					continue
				}
				exponent++ // Subnormals have no implicit leading bit.
			} else {
				mantissa |= 1 << 52
			}
			l.bottom = min(l.bottom, exponent+bits.TrailingZeros64(mantissa))
			l.top = max(l.top, exponent+bits.Len64(mantissa))
		}
	}
}

type latticePoint [3]int64
type latticeTriangle [3]latticePoint

func (l scanLattice) encode(t triangle) (out latticeTriangle) {
	for i, p := range t {
		for j, x := range p {
			// The scaled coordinate is an exact integer below 2^40.
			out[i][j] = int64(math.Ldexp(x, -l.bottom))
		}
	}
	return out
}

// latticeInt is signed two's-complement arithmetic modulo 2^128. The
// lattice range check guarantees the exact geometric results are in range.
type latticeInt struct {
	hi, lo uint64
}

func latticeProduct(a, b int64) latticeInt {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	hi -= uint64(a&(b>>63)) + uint64(b&(a>>63))
	return latticeInt{hi, lo}
}

func (a latticeInt) add(b latticeInt) latticeInt {
	lo, carry := bits.Add64(a.lo, b.lo, 0)
	return latticeInt{a.hi + b.hi + carry, lo}
}

func (a latticeInt) sub(b latticeInt) latticeInt {
	lo, borrow := bits.Sub64(a.lo, b.lo, 0)
	return latticeInt{a.hi - b.hi - borrow, lo}
}

func (a latticeInt) mul(b int64) latticeInt {
	hi, lo := bits.Mul64(a.lo, uint64(b))
	hi += a.hi*uint64(b) - (a.lo & uint64(b>>63))
	return latticeInt{hi, lo}
}

func (a latticeInt) sign() int {
	if int64(a.hi) < 0 {
		return -1
	}
	if a.hi|a.lo == 0 {
		return 0
	}
	return 1
}

func (a latticePoint) sub(b latticePoint) latticePoint {
	return latticePoint{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func (a latticePoint) cross(b latticePoint) [3]latticeInt {
	return [3]latticeInt{
		latticeProduct(a[1], b[2]).sub(latticeProduct(a[2], b[1])),
		latticeProduct(a[2], b[0]).sub(latticeProduct(a[0], b[2])),
		latticeProduct(a[0], b[1]).sub(latticeProduct(a[1], b[0])),
	}
}

func latticeDot(n [3]latticeInt, p latticePoint) latticeInt {
	return n[0].mul(p[0]).add(n[1].mul(p[1])).add(n[2].mul(p[2]))
}

type latticePlane struct {
	normal  [3]latticeInt
	x, y    int // Cyclic projection axes for a nonzero normal component.
	winding int
}

func (t latticeTriangle) plane() latticePlane {
	n := t[1].sub(t[0]).cross(t[2].sub(t[0]))
	for axis, component := range n {
		if sign := component.sign(); sign != 0 {
			return latticePlane{n, (axis + 1) % 3, (axis + 2) % 3, sign}
		}
	}
	return latticePlane{normal: n}
}

func (p latticePlane) orient(a, b, c latticePoint) int {
	abX, abY := b[p.x]-a[p.x], b[p.y]-a[p.y]
	acX, acY := c[p.x]-a[p.x], c[p.y]-a[p.y]
	return latticeProduct(abX, acY).sub(latticeProduct(abY, acX)).sign()
}

// latticeForbiddenContact classifies distinct, nondegenerate representatives
// on a common lattice. Its witnesses are the same as forbiddenContact's,
// expressed entirely as orientation signs.
func latticeForbiddenContact(a, b latticeTriangle) bool {
	planeB := b.plane()
	sidesA, confined := latticePlaneSides(a, b, planeB)
	if confined {
		return false
	}
	planeA := a.plane()
	sidesB, confined := latticePlaneSides(b, a, planeA)
	if confined {
		return false
	}
	return latticeEdgeWitness(a, b, planeB, sidesA) || latticeEdgeWitness(b, a, planeA, sidesB)
}

// A triangle on one side of the plane can meet it only in the convex hull
// of its on-plane vertices. If they are all shared, that contact is allowed.
func latticePlaneSides(t, u latticeTriangle, plane latticePlane) (sides [3]int, confined bool) {
	var positive, negative, unshared bool
	for i, p := range t {
		sign := latticeDot(plane.normal, p.sub(u[0])).sign()
		sides[i] = sign
		positive = positive || sign > 0
		negative = negative || sign < 0
		unshared = unshared || (sign == 0 && !slices.Contains(u[:], p))
	}
	return sides, positive != negative && !unshared
}

func latticeEdgeWitness(t, u latticeTriangle, plane latticePlane, sides [3]int) bool {
	for i, p := range t {
		j := (i + 1) % 3
		q := t[j]
		if sides[i] == 0 {
			if !slices.Contains(u[:], p) && plane.contains(u, p) {
				return true
			}
			if sides[j] == 0 && plane.crosses(u, p, q) {
				return true
			}
		}
		if sides[i]*sides[j] < 0 && latticePierces(u, p, q) {
			// A straddling edge cannot contain a shared vertex or be a
			// shared edge. Its interior witness is always forbidden.
			return true
		}
	}
	return false
}

func (p latticePlane) contains(t latticeTriangle, v latticePoint) bool {
	for i, a := range t {
		if p.orient(a, t[(i+1)%3], v)*p.winding < 0 {
			return false
		}
	}
	return true
}

func (p latticePlane) crosses(t latticeTriangle, a, b latticePoint) bool {
	for i, x := range t {
		y := t[(i+1)%3]
		// Endpoint contacts and collinear overlap have vertex witnesses
		// in one of the two traversal directions.
		if p.orient(a, b, x)*p.orient(a, b, y) < 0 &&
			p.orient(x, y, a)*p.orient(x, y, b) < 0 {
			return true
		}
	}
	return false
}

func latticePierces(t latticeTriangle, a, b latticePoint) bool {
	// At the line-plane intersection, the three directed edge tests
	// share the same nonzero factor: the line direction dotted with
	// the plane normal. Therefore their signs must agree, allowing
	// zeros for a boundary hit.
	line := b.sub(a)
	var positive, negative bool
	for i, p := range t {
		q := t[(i+1)%3]
		sign := latticeDot(line.cross(p.sub(a)), q.sub(a)).sign()
		positive = positive || sign > 0
		negative = negative || sign < 0
	}
	return !positive || !negative
}
