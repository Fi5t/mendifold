package mesh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
)

const selectHole = "Select the three distinct vertices of the only triangular opening in the current mesh"

// PreviewHole appends one triangle across the explicitly selected boundary.
// vertices names points in the source View, in any order. An empty format
// preserves the source encoding. No other surface edits are allowed.
func PreviewHole(ctx context.Context, data []byte, format string, vertices []int) ([]byte, View, error) {
	in, err := Parse(ctx, data)
	if ctx.Err() != nil {
		return nil, View{}, ctx.Err()
	}
	if err != nil {
		return nil, View{}, fmt.Errorf("malformed STL: %w", err)
	}
	enc, err := in.outputFormat(format)
	if err != nil {
		return nil, View{}, err
	}
	capFace, before, err := in.holeCap(ctx, vertices)
	if err != nil {
		return nil, View{}, err
	}
	plan := Input{facets: append(in.facets, facet{p: capFace, n: normal(capFace)}), format: enc}
	t, err := newTopology(ctx, plan.facets)
	if err != nil {
		return nil, View{}, err
	}
	planned, err := t.view(ctx, plan)
	if err != nil {
		return nil, View{}, err
	}
	if err := plan.checkHoleSurface(ctx, before, planned); err != nil {
		return nil, View{}, err
	}
	var buf bytes.Buffer
	if err := writeSTL(ctx, &buf, plan.facets, enc); err != nil {
		return nil, View{}, err
	}
	v, err := plan.verifyHole(ctx, buf.Bytes(), before)
	if err != nil {
		return nil, View{}, err
	}
	return buf.Bytes(), v, nil
}

func (in Input) holeCap(ctx context.Context, vertices []int) (triangle, Assessment, error) {
	var a Assessment
	if len(vertices) != 3 {
		return triangle{}, a, refuse("fill", "selection", "Filling requires an explicit selection of three vertices", selectHole)
	}
	t, err := newTopology(ctx, in.facets)
	if err != nil {
		return triangle{}, a, err
	}
	f := unordered(indexedFace(vertices))
	if f[0] < 0 || f[2] >= len(t.points) || f[0] == f[1] || f[1] == f[2] {
		return triangle{}, a, refuse("fill", "selection", "The selection contains repeated or unavailable vertices", selectHole)
	}
	a, err = t.assess(ctx, in.facets, nil)
	if err != nil {
		return triangle{}, a, err
	}
	switch {
	case a.DuplicateFaces != 0 || a.DegenerateFaces != 0:
		return triangle{}, a, refuse("fill", "invalid_faces", "The source contains duplicate or flat triangles", "Remove duplicate and flat triangles before selecting the opening")
	case a.OverincidentEdges != 0 || a.DisconnectedVertexLinks != 0:
		return triangle{}, a, refuse("fill", "nonmanifold", "The source has overloaded edges or disconnected vertex fans", "Separate surfaces that share only an edge or vertex before filling")
	case a.InconsistentWindingEdges != 0:
		return triangle{}, a, refuse("fill", "winding", "Adjacent faces traverse a shared edge in the same direction", "Correct the face winding before filling")
	case a.BoundaryEdges != 3:
		return triangle{}, a, refuse("fill", "boundary", fmt.Sprintf("Filling requires exactly three open edges across the mesh, found %d", a.BoundaryEdges), selectHole)
	}

	// Three distinct selected edges account for the entire boundary. Their
	// uses must all agree with one cyclic direction, which the cap reverses.
	var forward bool
	for i, e := range faceEdges(f) {
		uses := t.incident[e]
		if len(uses) != 1 {
			return triangle{}, a, refuse("fill", "selection", "The selected vertices do not bound the opening", selectHole)
		}
		along := uses[0].forward == (f[i] == e[0])
		if i == 0 {
			if unordered(t.faces[uses[0].face]) == f {
				return triangle{}, a, refuse("fill", "existing_face", "The selected triangle already exists", "Choose a mesh with a missing face to avoid a double surface")
			}
			forward = along
		} else if along != forward {
			return triangle{}, a, refuse("fill", "winding", "The boundary has no consistent traversal", "Correct the winding around the opening")
		}
	}
	if forward {
		f[1], f[2] = f[2], f[1]
	}
	capFace := triangle{t.points[f[0]], t.points[f[1]], t.points[f[2]]}
	if normal(capFace) == (point{}) {
		return triangle{}, a, refuse("fill", "flat_cap", "The boundary vertices are collinear", "Rebuild the boundary in a mesh editor before filling")
	}
	return capFace, a, nil
}

// verifyCandidate reparses and checks format, incidence and stored normals.
// Its repair ledger assumes a source parent for each face and permits rounding.
// Instead compare every ordered triple exactly and rescan the decoded surface.
func (plan Input) verifyHole(ctx context.Context, data []byte, before Assessment) (View, error) {
	var v View
	if _, err := verifyCandidate(ctx, data, plan.format, nil, nil, &v); err != nil {
		var r *Refusal
		if errors.As(err, &r) {
			return View{}, refuse("fill", r.Cause, r.Explanation, r.Action)
		}
		return View{}, err
	}
	if len(v.Faces) != len(plan.facets) {
		return View{}, refuse("fill", "facet_count", "Encoding changed the triangle count", preservePrecision)
	}
	decoded := Input{facets: make([]facet, len(v.Faces)), format: plan.format}
	for i, f := range v.Faces {
		if err := ctx.Err(); err != nil {
			return View{}, err
		}
		for j, id := range f.IDs {
			p := point(v.Points[id])
			if p != plan.facets[i].p[j] {
				return View{}, refuse("fill", "coordinates", "Encoding changed the coordinates or order of a triangle", preservePrecision)
			}
			decoded.facets[i].p[j] = p
		}
	}
	if err := decoded.checkHoleSurface(ctx, before, v); err != nil {
		return View{}, err
	}
	return v, nil
}

func (in Input) checkHoleSurface(ctx context.Context, before Assessment, v View) error {
	a := v.Assessment
	if !a.EdgeValid || a.DisconnectedVertexLinks != 0 || a.EdgeConnectedComponents != before.EdgeConnectedComponents ||
		a.Vertices != before.Vertices || a.Triangles != before.Triangles+1 {
		return refuse("fill", "topology", "Adding one triangle cannot close the mesh while preserving its vertices and shells", "Inspect the opening and its incident faces in a mesh editor")
	}
	records := make([][]int, a.EdgeConnectedComponents)
	for i, id := range v.ComponentIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		records[id] = append(records[id], i)
	}
	for _, shell := range records {
		sign, err := in.shellVolumeSign(ctx, shell)
		if err != nil {
			return err
		}
		if sign == 0 {
			return refuse("fill", "zero_volume", "A completed shell has zero signed volume", "Inspect the shells for overlapping or flattened surfaces")
		}
	}
	hits, err := in.Intersections(ctx)
	if err != nil {
		return err
	}
	if hits.Pairs != 0 {
		// The cap is last, so the first record in the pair is always original.
		i, j := hits.Examples[0][0], hits.Examples[0][1]
		first := location("face", i, in.facets[i].p[:]...)
		if j == before.Triangles {
			return refuse("fill", "cap_contact", "The new triangle would intersect or overlap the existing surface", "Clear the obstruction or leave this opening unfilled", first)
		}
		return refuse("fill", "source_contact", "Existing faces intersect or overlap", "Resolve the existing intersections before filling", first, location("face", j, in.facets[j].p[:]...))
	}
	return ctx.Err()
}
