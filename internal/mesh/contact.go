package mesh

import (
	"context"
	"fmt"
	"math/big"
	"slices"
)

func (b bounds) overlaps(c bounds) bool {
	for i := range 3 {
		if b.lower[i] > c.upper[i] || c.lower[i] > b.upper[i] {
			return false
		}
	}
	return true
}

type boundsTree struct {
	bounds      bounds
	left, right *boundsTree
	indices     []int
}

func buildBoundsTree(ctx context.Context, boxes []bounds, indices []int) (*boundsTree, error) {
	b := boxes[indices[0]]
	for _, i := range indices[1:] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b = b.include(boxes[i].lower).include(boxes[i].upper)
	}
	tree := &boundsTree{bounds: b}
	if len(indices) <= 8 {
		tree.indices = indices
		return tree, nil
	}
	d := sub(b.upper, b.lower)
	axis := 0
	for k := 1; k < 3; k++ {
		if d[k] > d[axis] {
			axis = k
		}
	}
	err := sortContext(ctx, indices, func(i, j int) int {
		a, b := boxes[i], boxes[j]
		x, y := a.lower[axis]/2+a.upper[axis]/2, b.lower[axis]/2+b.upper[axis]/2
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
		return i - j
	})
	if err != nil {
		return nil, err
	}
	mid := len(indices) / 2
	tree.left, err = buildBoundsTree(ctx, boxes, indices[:mid])
	if err != nil {
		return nil, err
	}
	tree.right, err = buildBoundsTree(ctx, boxes, indices[mid:])
	return tree, err
}

func (t *boundsTree) overlaps(ctx context.Context, boxes []bounds, b bounds, visit func(int) bool) bool {
	if ctx.Err() != nil {
		return false
	}
	if !t.bounds.overlaps(b) {
		return true
	}
	if t.left != nil {
		return t.left.overlaps(ctx, boxes, b, visit) && t.right.overlaps(ctx, boxes, b, visit)
	}
	for _, i := range t.indices {
		if boxes[i].overlaps(b) && !visit(i) {
			return false
		}
	}
	return true
}

func checkContacts(ctx context.Context, facets []facet, changed []bool) (int, error) {
	return checkCandidateContacts(ctx, facets, changed, nil, nil)
}

func checkCandidateContacts(ctx context.Context, facets []facet, changed []bool, input []facet, c *candidate) (int, error) {
	editedAny := false
	for _, edited := range changed {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if edited {
			editedAny = true
			break
		}
	}
	if !editedAny {
		return 0, nil
	}
	boxes := make([]bounds, len(facets))
	indices := make([]int, len(facets))
	for i, f := range facets {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		boxes[i] = triangleBounds(f.p)
		indices[i] = i
	}
	tree, err := buildBoundsTree(ctx, boxes, indices)
	if err != nil {
		return 0, err
	}
	count := 0
	for i, edited := range changed {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		if !edited {
			continue
		}
		var conflict int
		ok := tree.overlaps(ctx, boxes, boxes[i], func(j int) bool {
			if ctx.Err() != nil {
				return false
			}
			if i == j || (j < i && changed[j]) {
				return true
			}
			count++
			conflict = j
			return !forbiddenContact(facets[i].p, facets[j].p)
		})
		if err := ctx.Err(); err != nil {
			return count, err
		}
		if !ok {
			why := fmt.Sprintf("the proposed edit leaves an unexpected contact between output faces %d and %d", i, conflict)
			var locations []Location
			if c != nil {
				locations = c.sourceLocations(input, i, conflict)
			} else {
				why += ". No source locations are available without a repair plan"
			}
			return count, refuse("verify", "forbidden_contact", why, "Inspect the contact in the source editor and separate the surfaces before retrying", locations...)
		}
	}
	return count, nil
}

type exactPoint [3]*big.Int
type exactTriangle [3]exactPoint

func exactAdd(a, b exactPoint) exactPoint {
	return exactPoint{new(big.Int).Add(a[0], b[0]), new(big.Int).Add(a[1], b[1]), new(big.Int).Add(a[2], b[2])}
}
func exactSub(a, b exactPoint) exactPoint {
	return exactPoint{new(big.Int).Sub(a[0], b[0]), new(big.Int).Sub(a[1], b[1]), new(big.Int).Sub(a[2], b[2])}
}
func exactScale(a exactPoint, k *big.Int) exactPoint {
	return exactPoint{new(big.Int).Mul(a[0], k), new(big.Int).Mul(a[1], k), new(big.Int).Mul(a[2], k)}
}
func exactDot(a, b exactPoint) *big.Int {
	n := new(big.Int)
	for i := range a {
		n.Add(n, new(big.Int).Mul(a[i], b[i]))
	}
	return n
}
func exactCross(a, b exactPoint) exactPoint {
	var out exactPoint
	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		out[i] = new(big.Int).Sub(new(big.Int).Mul(a[j], b[k]), new(big.Int).Mul(a[k], b[j]))
	}
	return out
}
func exactZero(p exactPoint) bool { return p[0].Sign() == 0 && p[1].Sign() == 0 && p[2].Sign() == 0 }

func exactCoordinates(a, b triangle) (exactTriangle, exactTriangle, []exactPoint) {
	coords := make(map[point][3]*big.Rat, 6)
	shift := 0
	for _, t := range [2]triangle{a, b} {
		for _, p := range t {
			if _, found := coords[p]; found {
				continue
			}
			var q [3]*big.Rat
			for i, x := range p {
				q[i] = new(big.Rat).SetFloat64(x)
				shift = max(shift, q[i].Denom().BitLen()-1)
			}
			coords[p] = q
		}
	}
	encode := func(p point) exactPoint {
		var out exactPoint
		for i, r := range coords[p] {
			out[i] = new(big.Int).Lsh(r.Num(), uint(shift+1-r.Denom().BitLen()))
		}
		return out
	}
	var ea, eb exactTriangle
	var shared []exactPoint
	for i := range 3 {
		ea[i], eb[i] = encode(a[i]), encode(b[i])
		if slices.Contains(b[:], a[i]) {
			shared = append(shared, ea[i])
		}
	}
	return ea, eb, shared
}

// A triangle intersection is a convex polygon, segment or point. Its extreme
// points come from vertices on the other triangle, edges piercing its plane,
// or coplanar edge intersections. Test those witnesses on a common integer
// lattice, carrying the denominator for intersections between lattice points.
func forbiddenContact(a, b triangle) bool {
	u, v, shared := exactCoordinates(a, b)
	if len(shared) == 3 {
		return true
	}
	expected := func(p exactPoint, d *big.Int) bool {
		if len(shared) == 0 {
			return false
		}
		s := exactSub(p, exactScale(shared[0], d))
		if len(shared) == 1 {
			return exactZero(s)
		}
		t := exactSub(shared[1], shared[0])
		if !exactZero(exactCross(s, t)) {
			return false
		}
		projection := exactDot(s, t)
		return projection.Sign() >= 0 && projection.Cmp(new(big.Int).Mul(d, exactDot(t, t))) <= 0
	}
	return edgeWitness(u, v, expected) || edgeWitness(v, u, expected)
}

func edgeWitness(t, u exactTriangle, expected func(exactPoint, *big.Int) bool) bool {
	n := exactCross(exactSub(u[1], u[0]), exactSub(u[2], u[0]))
	if exactZero(n) {
		return true
	}
	one := big.NewInt(1)
	inside := func(p exactPoint, d *big.Int) bool {
		for i, x := range u {
			y := u[(i+1)%3]
			s := exactCross(exactSub(y, x), exactSub(p, exactScale(x, d)))
			if exactDot(s, n).Sign() < 0 {
				return false
			}
		}
		return true
	}
	var distance [3]*big.Int
	for i, p := range t {
		distance[i] = exactDot(exactSub(p, u[0]), n)
		if distance[i].Sign() == 0 && inside(p, one) && !expected(p, one) {
			return true
		}
	}
	for i, p := range t {
		j := (i + 1) % 3
		q, dp, dq := t[j], distance[i], distance[j]
		if dp.Sign()*dq.Sign() < 0 {
			d := new(big.Int).Abs(new(big.Int).Sub(dp, dq))
			r := exactAdd(exactScale(p, new(big.Int).Abs(dq)), exactScale(q, new(big.Int).Abs(dp)))
			if inside(r, d) && !expected(r, d) {
				return true
			}
		}
		if dp.Sign() == 0 && dq.Sign() == 0 && coplanarWitness(p, q, u, n, expected) {
			return true
		}
	}
	return false
}

func coplanarWitness(p, q exactPoint, u exactTriangle, n exactPoint, expected func(exactPoint, *big.Int) bool) bool {
	h := exactSub(q, p)
	for i, x := range u {
		k, z := exactSub(u[(i+1)%3], x), exactSub(x, p)
		d := exactDot(exactCross(h, k), n)
		if d.Sign() == 0 {
			continue
		} // Collinear overlap has a vertex witness.
		m, j := exactDot(exactCross(z, k), n), exactDot(exactCross(z, h), n)
		if d.Sign() < 0 {
			d.Neg(d)
			m.Neg(m)
			j.Neg(j)
		}
		if m.Sign() >= 0 && m.Cmp(d) <= 0 && j.Sign() >= 0 && j.Cmp(d) <= 0 {
			r := exactAdd(exactScale(p, d), exactScale(h, m))
			if !expected(r, d) {
				return true
			}
		}
	}
	return false
}
