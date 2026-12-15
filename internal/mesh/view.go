package mesh

import (
	"bytes"
	"context"
	"fmt"
)

// View preserves input order and vertex IDs. Count includes flat records,
// which occur in Groups.Flat but never in Faces. The desktop app enforces
// its own limits on coordinate magnitude and triangle count.
type View struct {
	Points     [][]float64 `json:"points"`
	Faces      []Face      `json:"faces"`
	Count      int         `json:"count"`
	Binary     bool        `json:"binary"`
	Groups     Groups      `json:"groups"`
	Assessment Assessment  `json:"assessment"`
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
		Points: make([][]float64, len(t.points)),
		Faces:  make([]Face, 0, len(t.faces)),
		Count:  len(t.faces), Binary: in.format == binarySTL,
		Groups: Groups{Multi: []Defect{}, Open: []Defect{}, Winding: []Defect{}, Duplicate: []Defect{}, Flat: []Defect{}, Contact: []Defect{}},
	}
	for i := range t.points {
		if err := ctx.Err(); err != nil {
			return View{}, err
		}
		v.Points[i] = t.points[i][:]
	}
	for i := range t.faces {
		if err := ctx.Err(); err != nil {
			return View{}, err
		}
		if !t.degenerate[i] {
			n := normal(in.facets[i].p)
			v.Faces = append(v.Faces, Face{IDs: t.faces[i][:], Normal: n[:]})
		}
	}
	var err error
	v.Assessment, err = t.assess(ctx, in.facets, &v.Groups)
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
