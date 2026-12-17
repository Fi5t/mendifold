package mesh

import (
	"context"
	"slices"
)

// ShellOrientation is an advisory verdict for one edge-connected component.
// Records contains the component's nondegenerate source records, including duplicates.
type ShellOrientation struct {
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Records []int  `json:"records"`
}

type orientationShell struct {
	box    bounds
	closed bool // Unique, embedded closed surface, irrespective of winding.
}

const (
	orientationNested    = "The shell is nested with another component."
	orientationUncertain = "Containment involving another component is uncertain."
)

// InspectSolids scans contacts and assesses orientation under an independent
// solid interpretation. Errors, including cancellation, discard both results.
func (in Input) InspectSolids(ctx context.Context) (Intersections, []ShellOrientation, error) {
	t, err := newTopology(ctx, in.facets)
	if err != nil {
		return Intersections{}, nil, err
	}
	shells, result, owner, err := in.orientationComponents(ctx, t)
	if err != nil {
		return Intersections{}, nil, err
	}
	// Contact can connect patches of an enclosure without joining their
	// edge-connected components. Keep the two partitions independent.
	contacts := make(disjointSet, len(shells))
	if err := checkOrientationLinks(ctx, t, shells, result, owner, contacts); err != nil {
		return Intersections{}, nil, err
	}
	hits, err := in.scanIntersections(ctx, t.degenerate, func(a, b int) {
		i, j := owner[a], owner[b]
		if i == j {
			shells[i].closed = false
			flagOrientation(&result[i], "The shell has self-intersections.")
		} else {
			contacts.join(i, j)
			flagOrientation(&result[i], "The shell has contact with another component.")
			flagOrientation(&result[j], "The shell has contact with another component.")
		}
	})
	if err != nil {
		return Intersections{}, nil, err
	}
	if err := in.checkOrientationContainment(ctx, shells, result); err != nil {
		return Intersections{}, nil, err
	}
	if err := in.checkOrientationGroups(ctx, shells, result, contacts); err != nil {
		return Intersections{}, nil, err
	}
	for i := range result {
		if err := ctx.Err(); err != nil {
			return Intersections{}, nil, err
		}
		shell := &result[i]
		if shell.Reason != "" {
			continue
		}
		sign, err := in.shellVolumeSign(ctx, shell.Records)
		if err != nil {
			return Intersections{}, nil, err
		}
		switch sign {
		case 1:
			shell.Status, shell.Reason = "outward", "The shell has positive signed volume."
		case -1:
			shell.Status, shell.Reason = "likely_inverted", "The shell has negative signed volume."
		default:
			flagOrientation(shell, "The shell has zero signed volume.")
		}
	}
	if err := ctx.Err(); err != nil {
		return Intersections{}, nil, err
	}
	return hits, result, nil
}

func flagOrientation(shell *ShellOrientation, reason string) {
	if shell.Reason == "" {
		shell.Status, shell.Reason = "indeterminate", reason
	}
}

func (in Input) orientationComponents(ctx context.Context, t topology) ([]orientationShell, []ShellOrientation, []int, error) {
	components, err := t.components(ctx, false)
	if err != nil {
		return nil, nil, nil, err
	}
	var shells []orientationShell
	result := []ShellOrientation{}
	owner := make([]int, len(t.faces))
	shellByRoot := make(map[int]int)
	unique := make(map[indexedFace]struct{})
	for record, face := range t.faces {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, err
		}
		if t.degenerate[record] {
			continue
		}
		root := components.root(record)
		id, found := shellByRoot[root]
		box := triangleBounds(in.facets[record].p)
		if !found {
			id = len(shells)
			shellByRoot[root] = id
			shells = append(shells, orientationShell{box: box, closed: true})
			result = append(result, ShellOrientation{})
		} else {
			shells[id].box = shells[id].box.include(box.lower).include(box.upper)
		}
		owner[record] = id
		result[id].Records = append(result[id].Records, record)
		key := unordered(face)
		if _, duplicate := unique[key]; duplicate {
			shells[id].closed = false
			flagOrientation(&result[id], "The shell has duplicate faces.")
		}
		unique[key] = struct{}{}
	}
	return shells, result, owner, nil
}

func checkOrientationLinks(ctx context.Context, t topology, shells []orientationShell, result []ShellOrientation, owner []int, contacts disjointSet) error {
	// A corner is a face incident at a vertex. Join corners across each
	// two-use edge. At a vertex of a two-use mesh, each corner already has
	// degree two in the link. A single component there proves one cycle.
	links := make(disjointSet, 3*len(t.faces))
	for _, edge := range t.edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		uses := t.incident[edge]
		id := owner[uses[0].face]
		if len(uses) != 2 {
			shells[id].closed = false
			flagOrientation(&result[id], "A shell edge does not have exactly two incident faces.")
			continue
		}
		a, b := uses[0], uses[1]
		if a.forward == b.forward {
			flagOrientation(&result[id], "The shell has inconsistent local winding.")
		}
		for _, vertex := range edge {
			links.join(3*a.face+slices.Index(t.faces[a.face][:], vertex), 3*b.face+slices.Index(t.faces[b.face][:], vertex))
		}
	}
	return checkOrientationVertices(ctx, t, shells, result, owner, links, contacts)
}

func checkOrientationVertices(ctx context.Context, t topology, shells []orientationShell, result []ShellOrientation, owner []int, links, contacts disjointSet) error {
	// Visit one shell at a time. The latest corner at each vertex witnesses
	// cross-shell contact and serves as the link root within the current shell.
	lastCorner := make([]int, len(t.points))
	for id, shell := range result {
		for _, record := range shell.Records {
			if err := ctx.Err(); err != nil {
				return err
			}
			for corner, vertex := range t.faces[record] {
				at := 3*record + corner
				prior := lastCorner[vertex] - 1
				if prior >= 0 {
					other := owner[prior/3]
					if other != id {
						contacts.join(id, other)
						const shared = "The shell shares a vertex with another component."
						flagOrientation(&result[other], shared)
						flagOrientation(&result[id], shared)
					} else if shells[id].closed && links.root(prior) != links.root(at) {
						shells[id].closed = false
						flagOrientation(&result[id], "A shell vertex does not have a single closed link.")
					}
				}
				lastCorner[vertex] = at + 1
			}
		}
	}
	return ctx.Err()
}
