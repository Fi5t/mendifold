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
	"math/big"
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
		return refuse("verify", "facet_count",
			fmt.Sprintf("serialized candidate changed the facet count from %d to %d. The count mismatch prevents reliable source location mapping", len(c.facets), len(got)),
			preservePrecision)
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
			locations := c.sourceLocations(in, i)
			return refuse("convert", "facet_collapse", fmt.Sprintf("serialization inverted or collapsed facet %d", i), preservePrecision, locations...)
		}
		for j, p := range f.p {
			if p != encodedPoint(planned[j], format) {
				locations := c.sourceLocations(in, i)
				return refuse("verify", "coordinates", fmt.Sprintf("serialized facet %d has unexpected coordinates", i), preservePrecision, locations...)
			}
			if other, ok := encodedToOriginal[p]; ok && other != planned[j] {
				return c.vertexMerge(ctx, i, other, planned[j], p, "")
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
		// Both sums must use the same cubic unit, even when rounding removes
		// the least significant bit of every vertex.
		lattice := scanLattice{bottom: 1024, top: -1074}
		for i := range got {
			if err := ctx.Err(); err != nil {
				return err
			}
			lattice.include(c.facets[i].p)
			lattice.include(got[i].p)
		}
		pre, err := measure(ctx, c.facets, lattice.bottom)
		if err != nil {
			return err
		}
		post, err := measure(ctx, got, lattice.bottom)
		if err != nil {
			return err
		}
		scale := pre.bounds.diagonal()
		if !finite(scale) || !finite(pre.area) || !finite(post.area) {
			return refuse("convert", "numeric_range",
				"serialization geometry bounds cannot be established. The whole-model calculation is outside numeric range and gives no source location", preservePrecision)
		}
		for i, f := range got {
			if err := ctx.Err(); err != nil {
				return err
			}
			for j, p := range f.p {
				if distance := magnitude(sub(p, c.facets[i].p[j])); distance > 1e-6*scale {
					original := c.facets[i].p[j]
					why := fmt.Sprintf("serialization displacement exceeds one millionth of the bounding-box diagonal. "+
						"A vertex moved %g model units (limit %g)", distance, 1e-6*scale)
					return refuse("convert", "displacement", why, preservePrecision, location("point", c.source[i], original))
				}
			}
		}
		delta := new(big.Int).Sub(post.volume6, pre.volume6)
		delta.Abs(delta)
		baseline := new(big.Int).Abs(pre.volume6)
		if math.Abs(pre.area-post.area) > 1e-4*pre.area || exceedsVolumeLimit(delta, baseline) {
			// Only the displayed measurements are rounded.
			volume := func(n *big.Int, divisor int64) *big.Float {
				v := new(big.Float).SetPrec(80).SetInt(n)
				v.SetMantExp(v, 3*lattice.bottom)
				return v.Quo(v, new(big.Float).SetInt64(6*divisor))
			}
			why := fmt.Sprintf("serialization exceeds 0.01%% area or oriented-volume preservation. "+
				"Area changed by %g square model units (limit %g), oriented volume by %.17g cubic model units (limit %.17g). "+
				"Whole-model measurements cannot identify a single source location",
				math.Abs(pre.area-post.area), 1e-4*pre.area, volume(delta, 1), volume(baseline, 10000))
			return refuse("convert", "measure_drift", why, preservePrecision)
		}
	}
	pairs, err := checkCandidateContacts(ctx, got, changed, in, c)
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

// The common factor 2^(3*bottom)/6 cancels. Equality is permitted, and
// a zero baseline permits only zero drift.
func exceedsVolumeLimit(delta, baseline *big.Int) bool {
	return new(big.Int).Mul(delta, big.NewInt(10000)).Cmp(baseline) > 0
}

const validationFailure = "serialized candidate failed edge or stored-normal validation"

// verifyCandidate checks a complete serialized file. When a repair plan is
// available, the exact same source, geometry and contact checks apply to
// previews and CLI output. A saved preview must also match the supplied bytes.
func verifyCandidate(ctx context.Context, data []byte, format encoding, source []facet, c *candidate, view *View) (*Assessment, error) {
	in, err := Parse(ctx, data)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, refuse("verify", "invalid_serialization",
			fmt.Sprintf("serialized candidate is malformed: %v. The file could not be decoded to identify a source location", err), preservePrecision)
	}
	if format != "" && in.format != format {
		return nil, refuse("verify", "unexpected_format",
			fmt.Sprintf("serialized candidate has unexpected format %s. A file format mismatch has no geometric location", in.format), preservePrecision)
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
		if c != nil && format == binarySTL {
			if err := c.findBinaryMerge(ctx, in.facets); err != nil {
				return &a, err
			}
		}
		return &a, refuse("verify", "invalid_candidate",
			fmt.Sprintf(validationFailure+". Edge valid %t, stored-normal mismatches %d. These totals do not isolate a source location",
				a.EdgeValid, a.StoredNormalMismatches),
			"Inspect the reported counts and retry using the original encoding")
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
