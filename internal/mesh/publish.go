package mesh

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

func encodedPoint(p point, format encoding) point {
	if format == binarySTL {
		for i, x := range p {
			p[i] = float64(float32(x))
		}
	}
	return cleanZero(p)
}

func writeSTL(ctx context.Context, w io.Writer, faces []facet, format encoding) error {
	b := bufio.NewWriter(w)
	if format == binarySTL {
		if uint64(len(faces)) > math.MaxUint32 {
			return fmt.Errorf("too many facets for binary STL")
		}
		var head [84]byte
		copy(head[:], "Mendifold")
		binary.LittleEndian.PutUint32(head[80:], uint32(len(faces)))
		if _, err := b.Write(head[:]); err != nil {
			return err
		}
	} else if _, err := fmt.Fprintln(b, "solid mendifold"); err != nil {
		return err
	}
	for _, f := range faces {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := f.p
		for i := range p {
			p[i] = encodedPoint(p[i], format)
		}
		n := point{}
		if finitePoint(p[0]) && finitePoint(p[1]) && finitePoint(p[2]) {
			n = normal(p)
		}
		if format == binarySTL {
			var record [50]byte
			for i, v := range [4]point{n, p[0], p[1], p[2]} {
				for j, x := range v {
					binary.LittleEndian.PutUint32(record[i*12+j*4:], math.Float32bits(float32(x)))
				}
			}
			if _, err := b.Write(record[:]); err != nil {
				return err
			}
		} else if _, err := fmt.Fprintf(b, "facet normal %g %g %g\nouter loop\nvertex %g %g %g\nvertex %g %g %g\nvertex %g %g %g\nendloop\nendfacet\n",
			n[0], n[1], n[2], p[0][0], p[0][1], p[0][2], p[1][0], p[1][1], p[1][2], p[2][0], p[2][1], p[2][2]); err != nil {
			return err
		}
	}
	if format == asciiSTL {
		if _, err := fmt.Fprintln(b, "endsolid mendifold"); err != nil {
			return err
		}
	}
	return b.Flush()
}

func validateCandidate(ctx context.Context, in []facet, c *candidate, got []facet, t topology, format encoding) error {
	if len(got) != len(c.facets) {
		return fmt.Errorf("serialized candidate changed the facet count")
	}
	encodedToOriginal := make(map[point]point)
	changed := make([]bool, len(got))
	rounded := false
	for i, f := range got {
		if err := ctx.Err(); err != nil {
			return err
		}
		planned := c.facets[i].p
		source := in[c.source[i]].p
		if dot(normal(planned), normal(f.p)) <= 0 {
			return fmt.Errorf("serialization inverted or collapsed facet %d", i)
		}
		for j, p := range f.p {
			if p != encodedPoint(planned[j], format) {
				return fmt.Errorf("serialized facet %d has unexpected coordinates", i)
			}
			if other, ok := encodedToOriginal[p]; ok && other != planned[j] {
				return fmt.Errorf("serialization merged distinct vertices at facet %d", i)
			}
			encodedToOriginal[p] = planned[j]
		}
		rounded = rounded || planned != f.p
		changed[i] = c.replacement[i] || planned != f.p
		if c.replacement[i] {
			c.ledger.SourceChanges[c.source[i]] = source
		}
	}
	if rounded {
		ids := make([]int, len(got))
		for i := range ids {
			if err := ctx.Err(); err != nil {
				return err
			}
			ids[i] = i
		}
		pre, err := measure(ctx, c.facets, ids)
		if err != nil {
			return err
		}
		post, err := measure(ctx, got, ids)
		if err != nil {
			return err
		}
		scale := pre.bounds.diagonal()
		if !finite(scale) || !finite(pre.area) || !finite(post.area) || !finite(pre.volume) || !finite(post.volume) {
			return fmt.Errorf("serialization geometry bounds cannot be established")
		}
		for i, f := range got {
			if err := ctx.Err(); err != nil {
				return err
			}
			for j, p := range f.p {
				if magnitude(sub(p, c.facets[i].p[j])) > 1e-6*scale {
					return fmt.Errorf("serialization displacement exceeds one millionth of the bounding-box diagonal")
				}
			}
		}
		if math.Abs(pre.area-post.area) > 1e-4*pre.area || math.Abs(pre.volume-post.volume) > 1e-4*math.Abs(pre.volume) {
			return fmt.Errorf("serialization exceeds 0.01%% area or oriented-volume preservation")
		}
	}
	pairs, err := checkContacts(ctx, got, changed)
	c.ledger.ContactPairs = pairs
	if err != nil {
		return err
	}
	c.ledger.Pinches, err = t.pinches(ctx)
	if err != nil {
		return err
	}
	for i, r := range c.ledger.Replacements {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.ledger.Replacements[i].Geometry = got[r.Output].p
	}
	return err
}

// verifyCandidate checks a complete serialized file. When a repair plan is
// available, the exact same source, geometry and contact checks apply to
// previews and CLI output. A saved preview must also match the supplied bytes.
func verifyCandidate(ctx context.Context, data []byte, format encoding, source []facet, c *candidate, view *View) (*Assessment, error) {
	in, err := Parse(ctx, data)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("serialized candidate is malformed: %w", err)
	}
	if format != "" && in.format != format {
		return nil, fmt.Errorf("serialized candidate has unexpected format %s", in.format)
	}
	t, err := newTopology(ctx, in.facets)
	if err != nil {
		return nil, err
	}
	var a Assessment
	if view != nil {
		*view, err = t.view(ctx, in)
		a = view.Assessment
	} else {
		a, err = t.assess(ctx, in.facets, nil)
	}
	if err != nil {
		return nil, err
	}
	if !a.EdgeValid || a.StoredNormalMismatches != 0 {
		return &a, fmt.Errorf("serialized candidate failed edge or stored-normal validation; inspect the reported counts")
	}
	if c != nil {
		if err := validateCandidate(ctx, source, c, in.facets, t, format); err != nil {
			return &a, err
		}
	}
	return &a, nil
}

// Publisher uses an exclusive link to publish a verified temporary file.
type Publisher struct {
	Link   func(string, string) error
	Remove func(string) error
}

func NewPublisher() Publisher {
	return Publisher{Link: os.Link, Remove: os.Remove}
}

// publishFile creates a neighboring file before any repair, closes and
// reopens it for verification, then links it without replacing a winner.
func (p Publisher) publishFile(out string,
	write func(io.Writer) (refusal, ioErr error), verify func([]byte) error) (warning string, refusal, ioErr error) {
	if _, err := os.Lstat(out); err == nil {
		return "", nil, fmt.Errorf("destination already exists: %s", out)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(out), ".mendifold-*")
	if err != nil {
		return "", nil, err
	}
	name := tmp.Name()
	defer func() {
		err := p.Remove(name)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		// Only a successful link commits the destination. A cleanup failure
		// after that point must not turn a completed save into a retry.
		if refusal == nil && ioErr == nil {
			warning = fmt.Sprintf("Could not remove temporary file %s: %v", name, err)
		} else if ioErr == nil {
			ioErr = fmt.Errorf("remove temporary candidate: %w", err)
		}
	}()

	refusal, writeErr := write(tmp)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return "", nil, err
	}
	if refusal != nil {
		return "", refusal, nil
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return "", nil, err
	}
	if err := verify(data); err != nil {
		return "", err, nil
	}
	if err := p.Link(name, out); err != nil {
		return "", nil, fmt.Errorf("publish verified STL: %w", err)
	}
	return "", nil, nil
}

func (p Publisher) repairFile(input []facet, out string, format encoding) (c candidate, result RepairResult, ioErr error) {
	ctx := context.Background()
	var prepareErr error
	result.Warning, result.Unresolved, ioErr = p.publishFile(out, func(w io.Writer) (error, error) {
		c, prepareErr = prepareRepair(ctx, input, format)
		if prepareErr != nil {
			return prepareErr, nil
		}
		return nil, writeSTL(ctx, w, c.facets, format)
	}, func(data []byte) error {
		var err error
		result.After, err = verifyCandidate(ctx, data, format, input, &c, nil)
		return err
	})
	if ioErr != nil {
		result.After = nil
	} else if prepareErr != nil {
		a, _ := (Input{facets: c.facets}).Assess(ctx)
		result.After = &a
	}
	return
}

// Publish saves an already verified preview. Recheck the staged bytes,
// edge contract and stored normals before atomic no-clobber publication.
func (p Publisher) Publish(path string, data []byte) (warning string, err error) {
	warning, refusal, ioErr := p.publishFile(path, func(w io.Writer) (error, error) {
		_, err := w.Write(data)
		return nil, err
	}, func(got []byte) error {
		if !bytes.Equal(got, data) {
			return fmt.Errorf("staged STL differs from preview")
		}
		_, err := verifyCandidate(context.Background(), got, "", nil, nil, nil)
		return err
	})
	return warning, errors.Join(refusal, ioErr)
}
