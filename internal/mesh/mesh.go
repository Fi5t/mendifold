package mesh

import (
	"context"
	"math"
	"math/big"
	"slices"
)

type point = [3]float64
type triangle = [3]point

type facet struct {
	p triangle
	n point
}

func add(a, b point) point           { return point{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b point) point           { return point{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a point, k float64) point { return point{a[0] * k, a[1] * k, a[2] * k} }
func dot(a, b point) float64         { return (a[0]*b[0] + a[1]*b[1]) + a[2]*b[2] }
func cross(a, b point) point {
	return point{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func magnitude(a point) float64 { return math.Hypot(math.Hypot(a[0], a[1]), a[2]) }
func unit(a point) point {
	m := max(math.Abs(a[0]), math.Abs(a[1]), math.Abs(a[2]))
	if m == 0 || !finite(m) {
		return point{}
	}
	v := point{a[0] / m, a[1] / m, a[2] / m}
	return scale(v, 1/magnitude(v))
}
func finite(x float64) bool    { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func finitePoint(p point) bool { return finite(p[0]) && finite(p[1]) && finite(p[2]) }
func cleanZero(p point) point {
	for i := range p {
		if p[i] == 0 {
			p[i] = 0
		}
	}
	return p
}

func areaVector(t triangle) point { return cross(sub(t[1], t[0]), sub(t[2], t[0])) }

// normal bounds the error of the entire direction. One reliable component
// proves non-collinearity but another can still dominate with the wrong sign.
func normal(t triangle) point {
	if t[0] == t[1] || t[1] == t[2] || t[2] == t[0] {
		return point{}
	}
	u, v := sub(t[1], t[0]), sub(t[2], t[0])
	n := cross(u, v)
	largestComponent := max(math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2]))
	if finite(largestComponent) && largestComponent >= 1e-290 {
		// Each product includes two rounded differences. Allow 2e-15
		// times the sum of magnitudes for those errors, multiplication
		// and subtraction. The scale floor makes underflow negligible.
		var maxError float64
		for i := range 3 {
			j, k := (i+1)%3, (i+2)%3
			bound := (math.Abs(u[j]*v[k]) + math.Abs(u[k]*v[j])) * 2e-15
			maxError = max(maxError, bound)
		}
		if maxError <= 1e-13*largestComponent {
			return unit(n)
		}
	}
	var a, b, nExact [3]*big.Rat
	for i := range 3 {
		origin := new(big.Rat).SetFloat64(t[0][i])
		a[i] = new(big.Rat).Sub(new(big.Rat).SetFloat64(t[1][i]), origin)
		b[i] = new(big.Rat).Sub(new(big.Rat).SetFloat64(t[2][i]), origin)
	}
	largest := new(big.Rat)
	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		nExact[i] = new(big.Rat).Sub(new(big.Rat).Mul(a[j], b[k]), new(big.Rat).Mul(a[k], b[j]))
		abs := new(big.Rat).Abs(nExact[i])
		if abs.Cmp(largest) > 0 {
			largest = abs
		}
	}
	if largest.Sign() == 0 {
		return point{}
	}
	for i := range n {
		n[i], _ = new(big.Rat).Quo(nExact[i], largest).Float64()
	}
	return unit(n)
}

func normalMatches(t triangle, stored point) bool {
	if !finitePoint(stored) || stored == (point{}) {
		return false
	}
	alignment := dot(normal(t), unit(stored))
	// The fast path's relative vector error is at most sqrt(3)*1e-13.
	// Normalization at most doubles it. Leave room for dot rounding
	// and determine the sign exactly for near-tangent stored normals.
	if math.Abs(alignment) > 1e-12 {
		return alignment > 0
	}
	f, n, _ := exactCoordinates(t, triangle{stored})
	return exactDot(exactCross(exactSub(f[1], f[0]), exactSub(f[2], f[0])), n[0]).Sign() > 0
}

type edge [2]int
type indexedFace [3]int
type edgeUse struct {
	face    int
	forward bool
}
type topology struct {
	points     []point
	index      map[point]int
	faces      []indexedFace
	degenerate []bool
	incident   map[edge][]edgeUse
	edges      []edge
}

func undirected(a, b int) edge {
	if a < b {
		return edge{a, b}
	}
	return edge{b, a}
}
func faceEdges(f indexedFace) [3]edge {
	return [3]edge{undirected(f[0], f[1]), undirected(f[1], f[2]), undirected(f[2], f[0])}
}
func newTopology(ctx context.Context, facets []facet) (topology, error) {
	t := topology{
		index:      make(map[point]int),
		faces:      make([]indexedFace, len(facets)),
		degenerate: make([]bool, len(facets)),
		incident:   make(map[edge][]edgeUse),
	}
	for i, f := range facets {
		if err := ctx.Err(); err != nil {
			return topology{}, err
		}
		for j, p := range f.p {
			id, found := t.index[p]
			if !found {
				id = len(t.points)
				t.points = append(t.points, p)
				t.index[p] = id
			}
			t.faces[i][j] = id
		}
		t.degenerate[i] = normal(f.p) == (point{})
		if t.degenerate[i] {
			continue
		}
		for j, e := range faceEdges(t.faces[i]) {
			if _, found := t.incident[e]; !found {
				t.edges = append(t.edges, e)
			}
			t.incident[e] = append(t.incident[e], edgeUse{i, t.faces[i][j] == e[0]})
		}
	}
	err := sortContext(ctx, t.edges, func(a, b edge) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}
		return a[1] - b[1]
	})
	return t, err
}

// A root stores its rank. Non-roots store the complemented parent index,
// so a new forest is zero-initialized. Union by rank bounds a root walk
// by the number of bits in an index, even before path compression.
type disjointSet []int

func (d disjointSet) root(i int) int {
	for d[i] < 0 {
		parent := ^d[i]
		if d[parent] < 0 {
			d[i] = d[parent]
		}
		i = parent
	}
	return i
}

func (d disjointSet) join(a, b int) {
	a, b = d.root(a), d.root(b)
	if a == b {
		return
	}
	if d[a] < d[b] {
		a, b = b, a
	}
	if d[a] == d[b] {
		d[a]++
	}
	d[b] = ^a
}

type Assessment struct {
	EdgeValid                bool `json:"edge_valid"`
	Triangles                int  `json:"triangles"`
	Vertices                 int  `json:"vertices"`
	BoundaryEdges            int  `json:"boundary_edges"`
	OverincidentEdges        int  `json:"overincident_edges"`
	InconsistentWindingEdges int  `json:"inconsistent_winding_edges"`
	DuplicateFaces           int  `json:"duplicate_faces"`
	DegenerateFaces          int  `json:"degenerate_faces"`
	DisconnectedVertexLinks  int  `json:"disconnected_vertex_links"`
	EdgeConnectedComponents  int  `json:"edge_connected_components"`
	StoredNormalMismatches   int  `json:"stored_normal_mismatches"`
}

func unordered(f indexedFace) indexedFace {
	slices.Sort(f[:])
	return f
}

func (t topology) components(ctx context.Context, interiorOnly bool) (disjointSet, error) {
	ds := make(disjointSet, len(t.faces))
	for _, e := range t.edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		uses := t.incident[e]
		if interiorOnly && len(uses) != 2 {
			continue
		}
		for _, u := range uses[1:] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			ds.join(uses[0].face, u.face)
		}
	}
	return ds, nil
}

func (t topology) pinches(ctx context.Context) ([]point, error) {
	links := make([][][2]int, len(t.points))
	for i, f := range t.faces {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if t.degenerate[i] {
			continue
		}
		for j, v := range f {
			links[v] = append(links[v], [2]int{f[(j+1)%3], f[(j+2)%3]})
		}
	}
	var bad []point
	for v, arcs := range links {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(arcs) == 0 {
			continue
		}
		keys := make(map[int]int, len(arcs))
		for _, arc := range arcs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for _, p := range arc {
				if _, ok := keys[p]; !ok {
					keys[p] = len(keys)
				}
			}
		}
		ds := make(disjointSet, len(keys))
		for _, arc := range arcs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			ds.join(keys[arc[0]], keys[arc[1]])
		}
		for i := range ds {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if ds.root(i) != ds.root(0) {
				bad = append(bad, t.points[v])
				break
			}
		}
	}
	return bad, nil
}

func (t topology) assess(ctx context.Context, facets []facet, view *View) (Assessment, error) {
	a := Assessment{Triangles: len(facets), Vertices: len(t.points)}
	ds, err := t.components(ctx, false)
	if err != nil {
		return Assessment{}, err
	}
	var groups *Groups
	var componentByRoot map[int]int
	if view != nil {
		groups = &view.Groups
		componentByRoot = make(map[int]int)
	}
	seen := make(map[indexedFace]bool, len(facets))
	for i, f := range t.faces {
		if err := ctx.Err(); err != nil {
			return Assessment{}, err
		}
		key := unordered(f)
		if seen[key] {
			a.DuplicateFaces++
			if groups != nil {
				groups.Duplicate = append(groups.Duplicate, Defect{IDs: t.faces[i][:]})
			}
		}
		seen[key] = true
		if t.degenerate[i] {
			a.DegenerateFaces++
			if groups != nil {
				groups.Flat = append(groups.Flat, Defect{IDs: t.faces[i][:]})
				view.FlatRecords = append(view.FlatRecords, i)
			}
			continue
		}
		// Only nondegenerate faces participate in unions, so each component
		// has exactly one drawable root. Counting needs no membership map.
		root := ds.root(i)
		if root == i {
			a.EdgeConnectedComponents++
		}
		if view != nil {
			// Match orientationComponents' first-record order regardless of root.
			id, found := componentByRoot[root]
			if !found {
				id = len(componentByRoot)
				componentByRoot[root] = id
			}
			n := normal(facets[i].p)
			view.Faces = append(view.Faces, Face{IDs: t.faces[i][:], Normal: n[:]})
			view.ComponentIDs = append(view.ComponentIDs, id)
		}
		if !normalMatches(facets[i].p, facets[i].n) {
			a.StoredNormalMismatches++
		}
		// Report edges in the direction and order they first appeared,
		// independent of the sorted edge traversal used for repair.
		for j, e := range faceEdges(f) {
			uses := t.incident[e]
			if uses[0].face != i {
				continue
			}
			var dst *[]Defect
			switch len(uses) {
			case 1:
				a.BoundaryEdges++
				if groups != nil {
					dst = &groups.Open
				}
			case 2:
				if uses[0].forward == uses[1].forward {
					a.InconsistentWindingEdges++
					if groups != nil {
						dst = &groups.Winding
					}
				}
			default:
				a.OverincidentEdges++
				if groups != nil {
					dst = &groups.Multi
				}
			}
			if dst != nil {
				*dst = append(*dst, Defect{IDs: []int{f[j], f[(j+1)%3]}, Uses: len(uses)})
			}
		}
	}
	pinches, err := t.pinches(ctx)
	if err != nil {
		return Assessment{}, err
	}
	a.DisconnectedVertexLinks = len(pinches)
	if groups != nil {
		for _, p := range pinches {
			if err := ctx.Err(); err != nil {
				return Assessment{}, err
			}
			groups.Contact = append(groups.Contact, Defect{IDs: []int{t.index[p]}})
		}
	}
	a.EdgeValid = len(facets) > 0 && a.BoundaryEdges+a.OverincidentEdges+a.InconsistentWindingEdges+a.DuplicateFaces+a.DegenerateFaces == 0
	return a, ctx.Err()
}
