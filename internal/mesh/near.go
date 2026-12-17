package mesh

import (
	"context"
	"errors"
	"math"
	"math/big"
	"slices"
)

const (
	nearThreshold    = 0x1p-20
	nearWorkLimit    = 2_000_000
	nearExampleLimit = 100
)

var errNearWorkLimit = errors.New("near-vertex scan incomplete (work limit exceeded). Inspect a smaller mesh")

// Proximity describes a completed advisory scan of the decoded input.
type Proximity struct {
	Threshold        float64    `json:"threshold"`
	BoundaryVertices int        `json:"boundary_vertices"`
	Pairs            uint64     `json:"pairs"`
	Examples         []NearPair `json:"examples"`
}

// NearPair uses View.Points IDs. Each measurement is independently nullable
// when rounding it to float64 would give zero or infinity.
type NearPair struct {
	IDs      [2]int        `json:"ids"`
	Points   [2][3]float64 `json:"points"`
	Distance *float64      `json:"distance"`
	Scale    *float64      `json:"scale"`
	Ratio    *float64      `json:"ratio"`
}

// NearVertices finds distinct, nonadjacent boundary points within 2^-20
// of both local edge scales. A gap may be intentional.
func (in Input) NearVertices(ctx context.Context) (Proximity, error) {
	return in.nearVertices(ctx, nearWorkLimit)
}

type nearVertex struct {
	boundary  bool
	neighbors []int
	scale2    float64
	radius    float64
	exact     *big.Int
}

type nearScan struct {
	topo      topology
	vertices  []nearVertex
	boxes     []bounds
	remaining int
	count     uint64
	first     []edge
}

func (in Input) nearVertices(ctx context.Context, limit int) (Proximity, error) {
	if err := ctx.Err(); err != nil {
		return Proximity{}, err
	}
	topo, err := newTopology(ctx, in.facets)
	if err != nil {
		return Proximity{}, err
	}
	s := nearScan{topo: topo, remaining: limit}
	ids, err := s.prepare(ctx)
	if err != nil {
		return Proximity{}, err
	}
	if len(ids) > 1 {
		tree, err := buildBoundsTree(ctx, s.boxes, ids)
		if err != nil {
			return Proximity{}, err
		}
		if err := s.visit(ctx, tree, tree); err != nil {
			return Proximity{}, err
		}
	}
	result := Proximity{
		Threshold: nearThreshold, BoundaryVertices: len(ids),
		Pairs: s.count, Examples: make([]NearPair, 0, len(s.first)),
	}
	for _, e := range s.first {
		scale2, err := s.exactScale(ctx, e)
		if err != nil {
			return Proximity{}, err
		}
		a, b := topo.points[e[0]], topo.points[e[1]]
		result.Examples = append(result.Examples, nearMeasurements(e, a, b, scale2))
	}
	if err := ctx.Err(); err != nil {
		return Proximity{}, err
	}
	return result, nil
}

func (s *nearScan) prepare(ctx context.Context) ([]int, error) {
	t := &s.topo
	s.vertices = make([]nearVertex, len(t.points))
	var ids []int
	for _, e := range t.edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(t.incident[e]) == 1 {
			for _, id := range e {
				if !s.vertices[id].boundary {
					ids = append(ids, id)
					s.vertices[id] = nearVertex{boundary: true, scale2: math.Inf(1), radius: math.Inf(1)}
				}
			}
		}
	}
	if len(ids) == 0 {
		return ids, nil
	}
	// Even a multiply-used interior edge can set a boundary point's scale.
	for _, e := range t.edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		d := sub(t.points[e[0]], t.points[e[1]])
		// Each edge bounds the search radius. Its length is at most
		// sqrt(3) times its largest coordinate difference. Use 2 for
		// rounding margin, or 4*MaxFloat64 if subtraction overflows.
		m := max(math.Abs(d[0]), math.Abs(d[1]), math.Abs(d[2]))
		r := min(2*nearThreshold*m, 4*nearThreshold*math.MaxFloat64)
		d2 := dot(d, d)
		for i, id := range e {
			v := &s.vertices[id]
			if v.boundary {
				v.scale2 = min(v.scale2, d2)
				v.radius = min(v.radius, r)
				v.neighbors = append(v.neighbors, e[1-i])
			}
		}
	}
	s.boxes = make([]bounds, len(t.points))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.boxes[id] = nearBounds(t.points[id], s.vertices[id].radius)
	}
	return ids, nil
}

// Round outwards even when scaling the radius underflowed.
func nearBounds(p point, r float64) bounds {
	inf := math.Inf(1)
	r = math.Nextafter(r, inf)
	var b bounds
	for i, x := range p {
		b.lower[i] = math.Nextafter(x-r, -inf)
		b.upper[i] = math.Nextafter(x+r, inf)
	}
	return b
}

func (s *nearScan) charge(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.remaining <= 0 {
		return errNearWorkLimit
	}
	s.remaining--
	return nil
}

// Each node-pair visit and every individual leaf pair costs one unit.
// On the diagonal recurse into LL, LR and RR only. Off the diagonal
// the subtrees are disjoint and we need their full Cartesian product.
func (s *nearScan) visit(ctx context.Context, a, b *boundsTree) error {
	if err := s.charge(ctx); err != nil {
		return err
	}
	if !a.bounds.overlaps(b.bounds) {
		return nil
	}
	if a.left != nil && a == b {
		if err := s.visit(ctx, a.left, a.left); err != nil {
			return err
		}
		if err := s.visit(ctx, a.left, a.right); err != nil {
			return err
		}
		return s.visit(ctx, a.right, a.right)
	}
	if a.left != nil {
		if err := s.visit(ctx, b, a.left); err != nil {
			return err
		}
		return s.visit(ctx, b, a.right)
	}
	if b.left != nil {
		if err := s.visit(ctx, a, b.left); err != nil {
			return err
		}
		return s.visit(ctx, a, b.right)
	}
	for k, i := range a.indices {
		others := b.indices
		if a == b {
			others = others[k+1:]
		}
		for _, j := range others {
			if err := s.charge(ctx); err != nil {
				return err
			}
			if !s.boxes[i].overlaps(pointBounds(s.topo.points[j])) || !s.boxes[j].overlaps(pointBounds(s.topo.points[i])) {
				continue
			}
			e := undirected(i, j)
			if len(s.topo.incident[e]) != 0 {
				continue
			}
			ok, err := s.qualifies(ctx, e)
			if err != nil {
				return err
			}
			if ok {
				s.record(e)
			}
		}
	}
	return nil
}

func (s *nearScan) record(e edge) {
	s.count++
	if len(s.first) == nearExampleLimit {
		last := s.first[nearExampleLimit-1]
		if slices.Compare(e[:], last[:]) >= 0 {
			return
		}
		s.first = s.first[:nearExampleLimit-1]
	}
	i, _ := slices.BinarySearchFunc(s.first, e, func(a, b edge) int { return slices.Compare(a[:], b[:]) })
	s.first = slices.Insert(s.first, i, e)
}
