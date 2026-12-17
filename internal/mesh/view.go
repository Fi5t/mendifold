package mesh

import (
	"bytes"
	"context"
	"fmt"
)

// View preserves input order and vertex IDs. Count includes flat records,
// which occur in Groups.Flat but never in Faces. ComponentIDs parallels
// Faces, numbering edge-connected shells from zero in first-face order.
// The desktop app enforces its own limits on coordinates and triangle count.
type View struct {
	Points       [][]float64 `json:"points"`
	Faces        []Face      `json:"faces"`
	ComponentIDs []int       `json:"component_ids"`
	FlatRecords  []int       `json:"flat_records,omitempty"`
	Count        int         `json:"count"`
	Binary       bool        `json:"binary"`
	Groups       Groups      `json:"groups"`
	Assessment   Assessment  `json:"assessment"`
}

type Face struct {
	IDs    []int     `json:"ids"`
	Normal []float64 `json:"normal"`
}

type Defect struct {
	IDs  []int `json:"ids"`
	Uses int   `json:"uses,omitempty"`
}

type Groups struct {
	Multi     []Defect `json:"multi"`
	Open      []Defect `json:"open"`
	Winding   []Defect `json:"winding"`
	Duplicate []Defect `json:"duplicate"`
	Flat      []Defect `json:"flat"`
	Contact   []Defect `json:"contact"`
}

func (t topology) view(ctx context.Context, in Input) (View, error) {
	v := View{
		Points:       make([][]float64, len(t.points)),
		Faces:        make([]Face, 0, len(t.faces)),
		ComponentIDs: make([]int, 0, len(t.faces)),
		Count:        len(t.faces),
		Binary:       in.format == binarySTL,
		Groups:       Groups{Multi: []Defect{}, Open: []Defect{}, Winding: []Defect{}, Duplicate: []Defect{}, Flat: []Defect{}, Contact: []Defect{}},
	}
	for i := range t.points {
		if err := ctx.Err(); err != nil {
			return View{}, err
		}
		v.Points[i] = t.points[i][:]
	}
	var err error
	v.Assessment, err = t.assess(ctx, in.facets, &v)
	if err != nil {
		return View{}, err
	}
	return v, nil
}

// Inspect returns the exact edge assessment and the associated render data.
func Inspect(ctx context.Context, data []byte) (View, error) {
	if err := ctx.Err(); err != nil {
		return View{}, err
	}
	in, err := Parse(ctx, data)
	if ctx.Err() != nil {
		return View{}, ctx.Err()
	}
	if err != nil {
		return View{}, fmt.Errorf("malformed STL: %w", err)
	}
	t, err := newTopology(ctx, in.facets)
	if err != nil {
		return View{}, err
	}
	return t.view(ctx, in)
}

// ScanView returns the CLI scan plus the matching indices in View.Faces.
func ScanView(ctx context.Context, data []byte, solids bool) (Intersections, [][2]int, []ShellOrientation, error) {
	in, err := Parse(ctx, data)
	if err != nil {
		return Intersections{}, nil, nil, err
	}
	var hits Intersections
	var shells []ShellOrientation
	if solids {
		hits, shells, err = in.InspectSolids(ctx)
	} else {
		hits, err = in.Intersections(ctx)
	}
	if err != nil {
		return Intersections{}, nil, nil, err
	}
	drawable := make([][2]int, len(hits.Examples))
	if len(drawable) == 0 {
		return hits, drawable, shells, nil
	}
	// View.Faces retains duplicate records and omits only degenerate ones.
	// Map the bounded set of example IDs without rebuilding the topology.
	indices := make(map[int]int, 2*len(drawable))
	last := 0
	for _, pair := range hits.Examples {
		indices[pair[0]], indices[pair[1]] = 0, 0
		last = max(last, pair[1])
	}
	next := 0
	for id, f := range in.facets[:last+1] {
		if err := ctx.Err(); err != nil {
			return Intersections{}, nil, nil, err
		}
		if _, needed := indices[id]; needed {
			indices[id] = next
		}
		if normal(f.p) != (point{}) {
			next++
		}
	}
	for i, pair := range hits.Examples {
		drawable[i] = [2]int{indices[pair[0]], indices[pair[1]]}
	}
	return hits, drawable, shells, nil
}

// Preview repairs without publishing. An empty format preserves the encoding.
// Reparse the bytes and verify against the original source before exposing
// either the candidate or its view.
func Preview(ctx context.Context, data []byte, format string) ([]byte, View, error) {
	if err := ctx.Err(); err != nil {
		return nil, View{}, err
	}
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
	c, err := prepareRepair(ctx, in.facets, enc)
	if err != nil {
		return nil, View{}, err
	}
	var buf bytes.Buffer
	if err := writeSTL(ctx, &buf, c.facets, enc); err != nil {
		return nil, View{}, err
	}
	var v View
	if _, err := verifyCandidate(ctx, buf.Bytes(), enc, in.facets, &c, &v); err != nil {
		return nil, View{}, err
	}
	return buf.Bytes(), v, nil
}
