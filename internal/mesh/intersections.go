package mesh

import (
	"context"
	"slices"
)

// Intersections summarizes forbidden contact pairs among unique, nondegenerate
// faces. Examples holds up to 100 pairs of original zero-based STL record IDs.
type Intersections struct {
	Pairs    uint64   `json:"pairs"`
	Faces    int      `json:"faces"`
	Examples [][2]int `json:"examples"`
}

// Intersections scans all shells for exact contacts beyond shared vertices and
// edges. Each unordered triangle is represented by its first source record.
func (in Input) Intersections(ctx context.Context) (Intersections, error) {
	return in.scanIntersections(ctx, nil, nil)
}

// scanIntersections can reuse the topology's degeneracy flags. The optional
// callback sees every forbidden pair, independently of the report example cap.
func (in Input) scanIntersections(ctx context.Context, degenerate []bool, hit func(int, int)) (Intersections, error) {
	if err := ctx.Err(); err != nil {
		return Intersections{}, err
	}
	var records, indices []int
	var boxes []bounds
	seen := make(map[triangle]struct{})
	lattice := scanLattice{bottom: 1024, top: -1074}
	for id, face := range in.facets {
		if err := ctx.Err(); err != nil {
			return Intersections{}, err
		}
		key := face.p
		slices.SortFunc(key[:], func(a, b point) int {
			return slices.Compare(a[:], b[:])
		})
		if _, found := seen[key]; found {
			continue
		}
		if (degenerate == nil && normal(face.p) == (point{})) || (degenerate != nil && degenerate[id]) {
			continue
		}
		seen[key] = struct{}{}
		indices = append(indices, len(records))
		records = append(records, id)
		boxes = append(boxes, triangleBounds(face.p))
		lattice.include(face.p)
	}

	if err := ctx.Err(); err != nil {
		return Intersections{}, err
	}
	result := Intersections{Examples: [][2]int{}}
	if len(records) < 2 {
		return result, nil
	}
	var latticeFaces []latticeTriangle
	if lattice.top-lattice.bottom <= scanLatticeBits {
		latticeFaces = make([]latticeTriangle, len(records))
		for i, id := range records {
			if err := ctx.Err(); err != nil {
				return Intersections{}, err
			}
			latticeFaces[i] = lattice.encode(in.facets[id].p)
		}
	}
	tree, err := buildBoundsTree(ctx, boxes, indices)
	if err != nil {
		return Intersections{}, err
	}
	affected := make([]bool, len(records))
	for i, original := range records[:len(records)-1] {
		a := in.facets[original].p
		ok := tree.overlaps(ctx, boxes, boxes[i], func(j int) bool {
			if ctx.Err() != nil {
				return false
			}
			// Each query sees both pair orders. Dense indices preserve the
			// source-record order, so only test the higher index here.
			if j <= i {
				return true
			}
			if latticeFaces != nil {
				if !latticeForbiddenContact(latticeFaces[i], latticeFaces[j]) {
					return true
				}
			} else if !mixedScaleContact(a, in.facets[records[j]].p) {
				return true
			}
			if hit != nil {
				hit(original, records[j])
			}
			result.Pairs++
			if !affected[i] {
				affected[i] = true
				result.Faces++
			}
			if !affected[j] {
				affected[j] = true
				result.Faces++
			}
			if len(result.Examples) < 100 {
				result.Examples = append(result.Examples, [2]int{original, records[j]})
			}
			return true
		})
		if !ok {
			return Intersections{}, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return Intersections{}, err
	}
	return result, nil
}
