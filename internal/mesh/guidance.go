package mesh

import (
	"context"
	"fmt"
	"slices"
)

// Refusal describes a geometric guard that prevented repair. Locations always
// refer to the original input and are empty when the guard cannot isolate a site.
type Refusal struct {
	Operation   string     `json:"operation"`
	Cause       string     `json:"cause"`
	Explanation string     `json:"explanation"`
	Action      string     `json:"action"`
	Locations   []Location `json:"locations"`
}

// Text clients need the evidence inline. The inspector presents each
// location separately, so keep it out of the short explanation.
func (r *Refusal) Error() string {
	return r.Explanation + describeSources(r.Locations) + ". " + r.Action
}

// Location identifies a zero-based STL record and original XYZ coordinates.
// A region marks an approximate parent triangle of generated geometry.
type Location struct {
	Kind   string      `json:"kind"`
	Record int         `json:"record"`
	Points [][]float64 `json:"points"`
}

func location(kind string, record int, points ...point) Location {
	l := Location{Kind: kind, Record: record, Points: make([][]float64, len(points))}
	for i := range points {
		l.Points[i] = points[i][:]
	}
	return l
}

func refuse(operation, cause, explanation, action string, locations ...Location) *Refusal {
	if locations == nil {
		locations = []Location{}
	}
	return &Refusal{Operation: operation, Cause: cause, Explanation: explanation, Action: action, Locations: locations}
}

const preservePrecision = "Retry with the original encoding to preserve coordinate precision"

// A failed conversion can afford to look back for the first occurrence.
// Successful verification needs no additional per-vertex provenance map.
func (c *candidate) vertexMerge(ctx context.Context, i int, first, second, encoded point, prefix string) error {
	for j, f := range c.facets[:i+1] {
		if err := ctx.Err(); err != nil {
			return err
		}
		if slices.Contains(f.p[:], first) {
			a, b := c.source[j], c.source[i]
			return refuse("convert", "vertex_merge",
				prefix+fmt.Sprintf("binary STL conversion merged distinct vertices. Both round to %v", encoded),
				preservePrecision, location("point", a, first), location("point", b, second))
		}
	}
	return refuse("convert", "vertex_merge", "serialization merged distinct vertices. The original pair could not be traced to source locations", preservePrecision)
}

// A merge can already fail edge validation, before the ordinary per-vertex
// check. Diagnose that refusal against the actual serialized coordinates.
func (c *candidate) findBinaryMerge(ctx context.Context, got []facet) error {
	if len(c.facets) != len(got) {
		return nil
	}
	seen := make(map[point]point)
	for i, f := range got {
		if err := ctx.Err(); err != nil {
			return err
		}
		for j, p := range f.p {
			original := c.facets[i].p[j]
			if p != encodedPoint(original, binarySTL) {
				return nil
			}
			if other, ok := seen[p]; ok && other != original {
				return c.vertexMerge(ctx, i, other, original, p, validationFailure+". ")
			}
			seen[p] = original
		}
	}
	return nil
}

// Include the other parent of every split point used by this descendant.
// A face split more than once can contribute different points to each child.
func (c *candidate) sourceLocations(input []facet, outputs ...int) []Location {
	var locations []Location
	seen := make(map[int]bool)
	add := func(kind string, id int) {
		if seen[id] {
			return
		}
		seen[id] = true
		p := input[id].p
		locations = append(locations, location(kind, id, p[:]...))
	}
	for _, i := range outputs {
		id := c.source[i]
		if !c.replacement[i] {
			add("face", id)
			continue
		}
		add("region", id)
		for _, s := range c.ledger.Splits {
			if slices.Contains(s.Pair[:], id) && slices.Contains(c.facets[i].p[:], s.Encoded) {
				for _, parent := range s.Pair {
					add("region", parent)
				}
			}
		}
	}
	return locations
}

func describeSources(locations []Location) string {
	var text string
	for _, l := range locations {
		switch l.Kind {
		case "edge":
			text += fmt.Sprintf(". On source face %d (zero-based), edge %v to %v", l.Record, l.Points[0], l.Points[1])
		case "point":
			text += fmt.Sprintf(". On source face %d (zero-based), point %v", l.Record, l.Points[0])
		case "region":
			text += fmt.Sprintf(". An approximate parent region is on source face %d (zero-based) at %v", l.Record, l.Points)
		case "face":
			text += fmt.Sprintf(". See source face %d (zero-based) at %v", l.Record, l.Points)
		}
	}
	return text
}
