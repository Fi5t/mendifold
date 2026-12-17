package mesh

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"slices"
)

const (
	maxPatchFaces       = 18
	maxPatchExtent      = .01
	maxPatchArea        = 3e-6
	maxPatchVolume      = 2e-11
	maxDiscardPatches   = 22
	maxDiscardFaces     = 198
	maxDiscardArea      = 5e-5
	maxDiscardVolume    = 3e-10
	maxSplitEdges       = 19
	maxTouchedFaces     = 71
	splitOffset         = .000002
	splitOffsetFraction = .1
)

type bounds struct{ lower, upper point }

func pointBounds(p point) bounds { return bounds{lower: p, upper: p} }
func (b bounds) include(p point) bounds {
	for i := range 3 {
		b.lower[i] = min(b.lower[i], p[i])
		b.upper[i] = max(b.upper[i], p[i])
	}
	return b
}
func triangleBounds(t triangle) bounds { return pointBounds(t[0]).include(t[1]).include(t[2]) }
func (b bounds) diagonal() float64     { return magnitude(sub(b.upper, b.lower)) }

type surfaceMeasure struct {
	bounds  bounds
	area    float64
	volume6 *big.Int
}

type compensatedSum struct{ value, correction float64 }

func (s *compensatedSum) add(x float64) {
	y := x - s.correction
	z := s.value + y
	s.correction = (z - s.value) - y
	s.value = z
}

// Closed oriented surfaces admit any common origin. Use zero and form the
// determinants on the integer lattice before doing any subtraction. A single
// floating-point translation can erase a thin shell far from the first face.
func measure(ctx context.Context, facets []facet, bottom int) (surfaceMeasure, error) {
	m := surfaceMeasure{bounds: pointBounds(facets[0].p[0]), volume6: new(big.Int)}
	var area compensatedSum
	for _, f := range facets {
		if err := ctx.Err(); err != nil {
			return surfaceMeasure{}, err
		}
		t := f.p
		for _, p := range t {
			m.bounds = m.bounds.include(p)
		}
		area.add(magnitude(areaVector(t)) * .5)
		a := orientationIntegerPoint(t[0], bottom)
		b := orientationIntegerPoint(t[1], bottom)
		c := orientationIntegerPoint(t[2], bottom)
		m.volume6.Add(m.volume6, exactDot(a, exactCross(b, c)))
	}
	m.area = area.value
	return m, nil
}

// Measure each sheet at a power-of-two scale near its bounding-box diagonal.
// Applying the scale to edge differences before multiplication keeps square
// and cubic terms representable even when their dimensional values are not.
type scaledSheetMeasure struct {
	diagonal     float64
	exponent     int
	area, volume float64
}

func measureScaledSheet(ctx context.Context, plan *candidate, ids []int) (scaledSheetMeasure, error) {
	facets := plan.facets
	origin := facets[ids[0]].p[0]
	box := pointBounds(origin)
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return scaledSheetMeasure{}, err
		}
		for _, p := range facets[id].p {
			box = box.include(p)
		}
	}
	diagonal := box.diagonal()
	if !finite(diagonal) || diagonal <= 0 {
		return scaledSheetMeasure{}, refuse("discard", "patch_range",
			"closed patch diagonal is outside the supported numeric range. Sheet bounds do not isolate a source location", inspectPatch)
	}
	_, exponent := math.Frexp(diagonal)
	difference := func(a, b point) point {
		return point{math.Ldexp(a[0]-b[0], -exponent), math.Ldexp(a[1]-b[1], -exponent), math.Ldexp(a[2]-b[2], -exponent)}
	}
	var area, volume compensatedSum
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return scaledSheetMeasure{}, err
		}
		a, b, c := facets[id].p[0], facets[id].p[1], facets[id].p[2]
		normal := cross(difference(b, a), difference(c, a))
		facetArea := magnitude(normal) * .5
		if facetArea == 0 {
			return scaledSheetMeasure{}, refuse("discard", "patch_range",
				"closed patch area cannot be established at the sheet scale",
				inspectPatch, location("face", plan.source[id], a, b, c))
		}
		area.add(facetArea)
		volume.add(dot(difference(a, origin), normal) / 6)
	}
	return scaledSheetMeasure{diagonal, exponent, area.value, volume.value}, nil
}

func (m scaledSheetMeasure) areaRatio(parent scaledSheetMeasure) float64 {
	a, ea := math.Frexp(m.area)
	b, eb := math.Frexp(parent.area)
	return math.Ldexp(a/b, ea-eb+2*(m.exponent-parent.exponent))
}

func (m scaledSheetMeasure) volumeRatio(parent scaledSheetMeasure) float64 {
	d := math.Ldexp(parent.diagonal, -parent.exponent)
	return math.Ldexp(math.Abs(m.volume)/(d*d*d), 3*(m.exponent-parent.exponent))
}

// Dimensional ledger values are optional. Eligibility uses the scaled values.
func dimensionalMeasure(value float64, exponent int) float64 {
	v := math.Ldexp(value, exponent)
	if !finite(v) {
		return 0
	}
	return v
}

type patchRecord struct {
	Faces                               []int      `json:"source_faces"`
	Parent                              int        `json:"parent_first_face"`
	Attachment                          [][2]point `json:"attachment"`
	Area                                float64    `json:"Area,omitempty"`
	Volume                              float64    `json:"Volume,omitempty"`
	Diagonal                            float64
	AreaRatio, VolumeRatio, ExtentRatio float64
}

type splitRecord struct {
	Edge     [2]point `json:"edge"`
	Pair     [2]int   `json:"source_faces"`
	Proposed point    `json:"proposed_point"`
	Encoded  point    `json:"encoded_point"`
}

type replacementRecord struct {
	Source   int      `json:"source_face"`
	Output   int      `json:"output_face"`
	Geometry triangle `json:"geometry"`
}

type editLedger struct {
	RemovedRecords []int               `json:"removed_duplicate_or_degenerate_records"`
	Patches        []patchRecord       `json:"discarded_patches"`
	Splits         []splitRecord       `json:"edge_splits"`
	Replacements   []replacementRecord `json:"replacements"`
	Pinches        []point             `json:"disconnected_vertex_links"`
	ContactPairs   int                 `json:"checked_contact_pairs"`
	SourceChanges  map[int]triangle    `json:"changed_source_geometry"`
}

type candidate struct {
	facets      []facet
	source      []int
	replacement []bool
	ledger      editLedger
}

func prepareRepair(ctx context.Context, input []facet, format encoding) (candidate, error) {
	c := candidate{ledger: editLedger{SourceChanges: make(map[int]triangle)}}
	t, err := newTopology(ctx, input)
	if err != nil {
		return c, err
	}
	seen := make(map[indexedFace]bool)
	for i, f := range t.faces {
		if err := ctx.Err(); err != nil {
			return c, err
		}
		k := unordered(f)
		if t.degenerate[i] || seen[k] {
			c.ledger.RemovedRecords = append(c.ledger.RemovedRecords, i)
			c.ledger.SourceChanges[i] = input[i].p
			continue
		}
		seen[k] = true
		c.source = append(c.source, i)
		c.facets = append(c.facets, input[i])
	}
	if len(c.facets) == 0 {
		return c, refuse("cleanup", "no_surface",
			"All faces are flat, so no positive-area facets remain. There is no surviving surface to mark a location on",
			"Restore faces with positive area in the source model and export it again")
	}
	t, err = newTopology(ctx, c.facets)
	if err != nil {
		return c, err
	}
	discarded, err := discardPatches(ctx, &c, t)
	if err != nil {
		return c, err
	}
	if err := orient(ctx, &c, t); err != nil {
		return c, err
	}
	if err := splitResidual(ctx, &c, t, discarded, format); err != nil {
		return c, err
	}
	return c, nil
}

func orient(ctx context.Context, c *candidate, t topology) error {
	facets := c.facets
	assigned := make([]bool, len(facets))
	flip := make([]bool, len(facets))
	for _, e := range t.edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		if uses := t.incident[e]; len(uses) == 1 {
			record := c.source[uses[0].face]
			a, b := t.points[e[0]], t.points[e[1]]
			return refuse("orient", "open_boundary",
				"Only one face remains on this edge after cleanup. Reversing faces cannot close the open boundary",
				"If the opening is unintended, close it in a mesh editor and retry", location("edge", record, a, b))
		}
	}
	for start := range facets {
		if err := ctx.Err(); err != nil {
			return err
		}
		if assigned[start] {
			continue
		}
		assigned[start] = true
		queue := []int{start}
		flips := 0
		for head := 0; head < len(queue); head++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			i := queue[head]
			if flip[i] {
				flips++
			}
			for _, e := range faceEdges(t.faces[i]) {
				uses := t.incident[e]
				if len(uses) != 2 {
					continue
				}
				a, b := uses[0], uses[1]
				if a.face != i {
					a, b = b, a
				}
				want := flip[i] != (a.forward == b.forward)
				if !assigned[b.face] {
					assigned[b.face] = true
					flip[b.face] = want
					queue = append(queue, b.face)
				} else if flip[b.face] != want {
					return refuse("orient", "winding_conflict",
						"this edge-connected region cannot be oriented consistently",
						"Check the surface winding and connectivity around this edge in the source editor",
						location("edge", c.source[i], t.points[e[0]], t.points[e[1]]), location("edge", c.source[b.face], t.points[e[0]], t.points[e[1]]))
				}
			}
		}
		invert := flips > len(queue)-flips
		for _, i := range queue {
			if err := ctx.Err(); err != nil {
				return err
			}
			if flip[i] != invert {
				f := &facets[i].p
				f[1], f[2] = f[2], f[1]
				for _, e := range faceEdges(t.faces[i]) {
					for j, u := range t.incident[e] {
						if err := ctx.Err(); err != nil {
							return err
						}
						if u.face == i {
							t.incident[e][j].forward = !u.forward
						}
					}
				}
				t.faces[i][1], t.faces[i][2] = t.faces[i][2], t.faces[i][1]
			}
		}
	}
	return nil
}

type sheet struct {
	faces      []int
	closed     bool
	attachment []edge
	parents    map[int]bool
}

const inspectPatch = "Inspect the attached sheets in the source editor and separate any shells that should remain independent"

func discardLimit(why string) error {
	return refuse("discard", "discard_limit", why+". The combined patch total has no single source location", inspectPatch)
}

func discardPatches(ctx context.Context, c *candidate, t topology) ([]bool, error) {
	ds, err := t.components(ctx, true)
	if err != nil {
		return nil, err
	}
	sheets := make(map[int]*sheet)
	var roots []int
	for i := range t.faces {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		root := ds.root(i)
		s := sheets[root]
		if s == nil {
			s = &sheet{closed: true, parents: make(map[int]bool)}
			sheets[root] = s
			roots = append(roots, root)
		}
		s.faces = append(s.faces, i)
	}
	for _, e := range t.edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		uses := t.incident[e]
		if len(uses) == 2 {
			if uses[0].forward == uses[1].forward {
				sheets[ds.root(uses[0].face)].closed = false
			}
			continue
		}
		groups := make(map[int][]edgeUse)
		for _, u := range uses {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			root := ds.root(u.face)
			groups[root] = append(groups[root], u)
		}
		for root, local := range groups {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			s := sheets[root]
			if len(local) != 2 || local[0].forward == local[1].forward {
				s.closed = false
			}
			if len(groups) == 1 {
				continue
			}
			s.attachment = append(s.attachment, e)
			for other := range groups {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if other != root {
					s.parents[other] = true
				}
			}
		}
	}
	discarded := make([]bool, len(c.facets))
	removedRoots := make(map[int]bool)
	parentRoots := make(map[int]bool)
	type totals struct{ area, volume float64 }
	parentTotals := make(map[int]totals)
	measures := make(map[int]scaledSheetMeasure)
	measureSheet := func(id int) (scaledSheetMeasure, error) {
		m, ok := measures[id]
		if !ok {
			var err error
			m, err = measureScaledSheet(ctx, c, sheets[id].faces)
			if err != nil {
				return m, err
			}
			measures[id] = m
		}
		return m, nil
	}
	// Point to a real incident record even if the first face of the sheet
	// does not itself contain the attachment.
	patchFailure := func(cause, why string, e edge) error {
		id := c.source[t.incident[e][0].face]
		a, b := t.points[e[0]], t.points[e[1]]
		return refuse("discard", cause, why, inspectPatch, location("edge", id, a, b))
	}
	faceCount := 0
	for _, root := range roots {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s := sheets[root]
		if !s.closed || len(s.attachment) == 0 {
			continue
		}
		p, err := measureSheet(root)
		if err != nil {
			return nil, err
		}
		parents := make([]int, 0, len(s.parents))
		for id := range s.parents {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			other := sheets[id]
			// A closed sheet clearly smaller than this one can be
			// considered for discard, but cannot serve as its parent.
			if !other.closed {
				parents = append(parents, id)
				continue
			}
			m, err := measureSheet(id)
			if err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				return nil, patchFailure("patch_range", "closed patch ownership: cannot establish the area of an attached sheet", s.attachment[0])
			}
			if m.areaRatio(p) > 1 {
				parents = append(parents, id)
			}
		}
		if len(parents) == 0 {
			continue
		}
		if len(parents) != 1 || len(s.parents) != 1 {
			return nil, patchFailure("patch_ownership", fmt.Sprintf("ambiguous closed patch ownership at source face %d", c.source[s.faces[0]]), s.attachment[0])
		}
		parent := parents[0]
		m, err := measureSheet(parent)
		if err != nil {
			return nil, err
		}
		for _, e := range s.attachment {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			uses := t.incident[e]
			if len(uses) != 4 {
				return nil, patchFailure("patch_attachment", "patch attachment does not leave two opposed uses", e)
			}
			var remaining []edgeUse
			for _, u := range uses {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if ds.root(u.face) == parent {
					remaining = append(remaining, u)
				}
			}
			if len(remaining) != 2 || remaining[0].forward == remaining[1].forward {
				return nil, patchFailure("patch_attachment", "patch attachment does not leave two opposed uses", e)
			}
		}
		r := patchRecord{
			Parent:      c.source[sheets[parent].faces[0]],
			Area:        dimensionalMeasure(p.area, 2*p.exponent),
			Volume:      dimensionalMeasure(math.Abs(p.volume), 3*p.exponent),
			Diagonal:    p.diagonal,
			AreaRatio:   p.areaRatio(m),
			VolumeRatio: p.volumeRatio(m),
			ExtentRatio: p.diagonal / m.diagonal,
		}
		switch {
		case len(s.faces) > maxPatchFaces:
			return nil, patchFailure("patch_limit", fmt.Sprintf("closed patch ownership: face-count guard (%d > %d)", len(s.faces), maxPatchFaces), s.attachment[0])
		case !(r.ExtentRatio <= maxPatchExtent):
			return nil, patchFailure("patch_limit", fmt.Sprintf("closed patch ownership: extent guard (%.9g > %g)", r.ExtentRatio, maxPatchExtent), s.attachment[0])
		case !(r.AreaRatio <= maxPatchArea):
			return nil, patchFailure("patch_limit", fmt.Sprintf("closed patch ownership: area guard (%.9g > %g)", r.AreaRatio, maxPatchArea), s.attachment[0])
		case !(r.VolumeRatio <= maxPatchVolume):
			return nil, patchFailure("patch_limit", fmt.Sprintf("closed patch ownership: volume guard (%.9g > %g)", r.VolumeRatio, maxPatchVolume), s.attachment[0])
		}
		if removedRoots[parent] || parentRoots[root] {
			return nil, patchFailure("patch_ownership", "ambiguous nested patch ownership", s.attachment[0])
		}
		removedRoots[root], parentRoots[parent] = true, true
		a := parentTotals[parent]
		a.area += r.AreaRatio
		a.volume += r.VolumeRatio
		parentTotals[parent] = a
		faceCount += len(s.faces)
		switch {
		case len(c.ledger.Patches)+1 > maxDiscardPatches:
			return nil, discardLimit(fmt.Sprintf("aggregate patch discard patch count guard (%d > %d)", len(c.ledger.Patches)+1, maxDiscardPatches))
		case faceCount > maxDiscardFaces:
			return nil, discardLimit(fmt.Sprintf("aggregate patch discard face count guard (%d > %d)", faceCount, maxDiscardFaces))
		case a.area > maxDiscardArea:
			return nil, discardLimit(fmt.Sprintf("aggregate patch discard area guard (%.9g > %g)", a.area, maxDiscardArea))
		case a.volume > maxDiscardVolume:
			return nil, discardLimit(fmt.Sprintf("aggregate patch discard volume guard (%.9g > %g)", a.volume, maxDiscardVolume))
		}
		for _, i := range s.faces {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			discarded[i] = true
			r.Faces = append(r.Faces, c.source[i])
			c.ledger.SourceChanges[c.source[i]] = c.facets[i].p
		}
		for _, e := range s.attachment {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			r.Attachment = append(r.Attachment, [2]point{t.points[e[0]], t.points[e[1]]})
		}
		c.ledger.Patches = append(c.ledger.Patches, r)
	}
	for _, root := range roots {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s := sheets[root]
		if s.closed && len(s.attachment) > 0 && !removedRoots[root] {
			for _, e := range s.attachment {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				for _, u := range t.incident[e] {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					other := ds.root(u.face)
					if other != root && !removedRoots[other] && sheets[other].closed {
						return nil, patchFailure("patch_ownership", fmt.Sprintf("ambiguous closed patch ownership at source face %d", c.source[s.faces[0]]), e)
					}
				}
			}
		}
	}
	return discarded, nil
}

const inspectSplit = "Inspect the shared edges and separate the incident sheets in the source editor"

func splitResidual(ctx context.Context, c *candidate, t topology, discarded []bool, format encoding) error {
	type residual struct {
		edge edge
		uses [4]edgeUse
	}
	splitFailure := func(cause, why string, e edge, face int) error {
		id := c.source[face]
		a, b := t.points[e[0]], t.points[e[1]]
		return refuse("split", cause, why, inspectSplit, location("edge", id, a, b))
	}
	var neighborhood []residual
	touched := make([]bool, len(t.faces))
	touchedFaces := 0
	for _, e := range t.edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		var r residual
		count := 0
		for _, u := range t.incident[e] {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !discarded[u.face] {
				if count < len(r.uses) {
					r.uses[count] = u
				}
				count++
			}
		}
		if count <= 2 {
			continue
		}
		if count != len(r.uses) {
			return splitFailure("edge_incidence", fmt.Sprintf("residual edge with %d uses; expected four", count), e, r.uses[0].face)
		}
		r.edge = e
		neighborhood = append(neighborhood, r)
		for _, u := range r.uses {
			if !touched[u.face] {
				touched[u.face] = true
				touchedFaces++
			}
		}
	}
	if len(neighborhood) > maxSplitEdges {
		return refuse("split", "split_limit",
			fmt.Sprintf("residual edge count exceeds split guard (%d > %d)", len(neighborhood), maxSplitEdges)+
				". The combined split count has no single source location", inspectSplit)
	}
	if touchedFaces > maxTouchedFaces {
		return refuse("split", "split_limit",
			fmt.Sprintf("touched face count exceeds split guard (%d > %d)", touchedFaces, maxTouchedFaces)+
				". The combined split count has no single source location", inspectSplit)
	}

	// The neighborhood is frozen. Each edge contributes exactly four extra
	// triangles, so 71 touched faces and 19 edges imply at most 147 replacements.
	used := make(map[point]bool, len(t.points))
	for _, p := range t.points {
		if err := ctx.Err(); err != nil {
			return err
		}
		used[encodedPoint(p, format)] = true
	}
	bySource := make([][]indexedFace, len(t.faces))
	for i, f := range t.faces {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !discarded[i] {
			bySource[i] = []indexedFace{f}
		}
	}
	for _, r := range neighborhood {
		if err := ctx.Err(); err != nil {
			return err
		}
		e := r.edge
		a, b := t.points[e[0]], t.points[e[1]]
		axis := unit(sub(b, a))
		mid := add(scale(a, .5), scale(b, .5))
		var forward, reverse []int
		radial := make(map[int]point, 4)
		for _, u := range r.uses {
			if u.forward {
				forward = append(forward, u.face)
			} else {
				reverse = append(reverse, u.face)
			}
			for _, v := range t.faces[u.face] {
				if v == e[0] || v == e[1] {
					continue
				}
				d := sub(t.points[v], mid)
				radial[u.face] = unit(sub(d, scale(axis, dot(d, axis))))
			}
		}
		if len(forward) != 2 || len(reverse) != 2 || axis == (point{}) {
			return splitFailure("unpaired_edge", "residual four-use edge lacks opposed pairings", e, r.uses[0].face)
		}
		alignment := func(i, j int) float64 { return dot(radial[forward[i]], radial[reverse[j]]) }
		direct, swapped := alignment(0, 0)+alignment(1, 1), alignment(0, 1)+alignment(1, 0)
		if math.Abs(direct-swapped) <= 1e-12 {
			return splitFailure("ambiguous_pairing", fmt.Sprintf("ambiguous radial pairing at source face %d (score gap %g <= 1e-12)", c.source[forward[0]], math.Abs(direct-swapped)), e, forward[0])
		}
		if swapped > direct {
			reverse[0], reverse[1] = reverse[1], reverse[0]
		}
		for k, i := range forward {
			j := reverse[k]
			if radial[i] == (point{}) || radial[j] == (point{}) {
				return splitFailure("radial_direction", "cannot resolve radial direction on residual edge", e, i)
			}
			d := add(radial[i], radial[j])
			if magnitude(d) < 1e-9 {
				d = cross(axis, radial[i])
			}
			limit := min(splitOffsetFraction*magnitude(sub(b, a)), splitOffset)
			step := scale(unit(d), limit)
			encodedA, encodedB := encodedPoint(a, format), encodedPoint(b, format)
			encodedMid := add(scale(encodedA, .5), scale(encodedB, .5))
			encodedLimit := min(splitOffsetFraction*magnitude(sub(encodedB, encodedA)), splitOffset)
			var proposed, p point
			valid := false
			for _, direction := range [2]float64{1, -1} {
				proposed = add(mid, scale(step, direction))
				p = encodedPoint(proposed, format)
				valid = finitePoint(p) && !used[p] && p != encodedPoint(mid, format) &&
					magnitude(sub(proposed, p)) <= limit && magnitude(sub(p, mid)) <= 2*limit &&
					magnitude(sub(p, encodedMid)) <= 2*encodedLimit
				if valid {
					break
				}
			}
			if !valid {
				why := fmt.Sprintf("split midpoint collision, collapse or displacement after encoding "+
					"(encoding error limit %g model units, midpoint limits %g and %g model units)",
					limit, 2*limit, 2*encodedLimit)
				return refuse("split", "midpoint", why, inspectSplit,
					location("edge", c.source[i], a, b), location("edge", c.source[j], a, b))
			}
			used[p] = true
			id := len(t.points)
			t.points = append(t.points, p)
			for _, source := range [2]int{i, j} {
				pieces, ok := splitFace(bySource[source], e, id)
				if !ok {
					return splitFailure("descendant", fmt.Sprintf("expected unique descendant for source face %d", c.source[source]), e, source)
				}
				bySource[source] = pieces
			}
			c.ledger.Splits = append(c.ledger.Splits, splitRecord{Edge: [2]point{a, b}, Pair: [2]int{c.source[i], c.source[j]}, Proposed: proposed, Encoded: p})
		}
	}
	var out []facet
	var ancestry []int
	for i, pieces := range bySource {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, f := range pieces {
			p := triangle{t.points[f[0]], t.points[f[1]], t.points[f[2]]}
			if touched[i] {
				if dot(normal(p), normal(c.facets[i].p)) <= 0 {
					return refuse("split", "split_collapse", "the split would invert or collapse a source face",
						inspectSplit, location("face", c.source[i], c.facets[i].p[:]...))
				}
				c.ledger.Replacements = append(c.ledger.Replacements, replacementRecord{Source: c.source[i], Output: len(out), Geometry: p})
			}
			out = append(out, facet{p: p, n: normal(p)})
			ancestry = append(ancestry, c.source[i])
			c.replacement = append(c.replacement, touched[i])
		}
	}
	c.facets, c.source = out, ancestry
	return nil
}

func splitFace(pieces []indexedFace, e edge, mid int) ([]indexedFace, bool) {
	for i, f := range pieces {
		for k, side := range faceEdges(f) {
			if side != e {
				continue
			}
			a, b, c := f[k], f[(k+1)%3], f[(k+2)%3]
			return slices.Replace(pieces, i, i+1, indexedFace{a, mid, c}, indexedFace{mid, b, c}), true
		}
	}
	return pieces, false
}
