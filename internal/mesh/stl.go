package mesh

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type encoding string

const (
	binarySTL encoding = "binary"
	asciiSTL  encoding = "ascii"
)

func parseSTL(ctx context.Context, data []byte) ([]facet, encoding, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if len(data) >= 84 {
		count := binary.LittleEndian.Uint32(data[80:84])
		if 84+50*uint64(count) == uint64(len(data)) {
			faces, err := parseBinary(ctx, data[84:], int(count))
			return faces, binarySTL, err
		}
	}
	faces, err := parseASCII(ctx, data)
	return faces, asciiSTL, err
}

func parseBinary(ctx context.Context, records []byte, count int) ([]facet, error) {
	if count == 0 {
		return nil, fmt.Errorf("empty STL")
	}
	faces := make([]facet, count)
	for i := range faces {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		record := records[50*i : 50*(i+1)]
		read := func(offset int) point {
			coord := func(j int) float64 {
				return float64(math.Float32frombits(binary.LittleEndian.Uint32(record[j : j+4])))
			}
			return cleanZero(point{coord(offset), coord(offset + 4), coord(offset + 8)})
		}
		faces[i].n = read(0)
		for j := range 3 {
			p := read(12 + 12*j)
			if !finitePoint(p) {
				return nil, fmt.Errorf("facet %d has a nonfinite vertex", i+1)
			}
			faces[i].p[j] = p
		}
	}
	return faces, nil
}

var decimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

type asciiTokens struct {
	rest string
}

func (t *asciiTokens) take() string {
	t.rest = strings.TrimLeftFunc(t.rest, unicode.IsSpace)
	end := strings.IndexFunc(t.rest, unicode.IsSpace)
	if end < 0 {
		word := t.rest
		t.rest = ""
		return word
	}
	word := t.rest[:end]
	t.rest = t.rest[end:]
	return word
}

// Only grammar keywords are case-insensitive. Solid names retain their case.
func keyword(token, expected string) bool {
	return len(token) == len(expected) && strings.EqualFold(token, expected)
}

func (t *asciiTokens) expect(words ...string) error {
	for _, word := range words {
		if !keyword(t.take(), word) {
			return fmt.Errorf("expected %q", word)
		}
	}
	return nil
}

func (t *asciiTokens) triple(vertex bool) (point, error) {
	var p point
	for i := range p {
		word := t.take()
		x, err := strconv.ParseFloat(word, 64)
		if !decimal.MatchString(word) && (err != nil || finite(x)) {
			return p, fmt.Errorf("invalid coordinate %q", word)
		}
		if vertex && (err != nil || !finite(x)) {
			return p, fmt.Errorf("invalid vertex coordinate %q", word)
		}
		p[i] = x
	}
	return cleanZero(p), nil
}

func parseASCII(ctx context.Context, data []byte) ([]facet, error) {
	for chunk := range slices.Chunk(data, 65536) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if bytes.IndexByte(chunk, 0) >= 0 {
			return nil, fmt.Errorf("invalid binary layout or NUL in ASCII STL")
		}
	}
	head, body, ok := strings.Cut(strings.TrimSpace(string(data)), "\n")
	header := strings.Fields(head)
	if !ok || len(header) == 0 || !keyword(header[0], "solid") {
		return nil, fmt.Errorf("expected ASCII solid header or complete binary records")
	}
	t := asciiTokens{rest: body}
	var faces []facet
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		word := t.take()
		if keyword(word, "endsolid") {
			break
		}
		if !keyword(word, "facet") {
			return nil, fmt.Errorf("expected facet or endsolid")
		}
		f, err := t.facet()
		if err != nil {
			return nil, fmt.Errorf("facet %d: %w", len(faces)+1, err)
		}
		faces = append(faces, f)
	}
	// A footer name is optional and belongs to the footer line.
	nameLine, rest, _ := strings.Cut(t.rest, "\n")
	name := strings.Join(strings.Fields(nameLine), " ")
	if strings.TrimSpace(rest) != "" || (name != "" && name != strings.Join(header[1:], " ")) {
		return nil, fmt.Errorf("unexpected data after endsolid")
	}
	if len(faces) == 0 {
		return nil, fmt.Errorf("empty STL")
	}
	return faces, nil
}

func (t *asciiTokens) facet() (facet, error) {
	var f facet
	if err := t.expect("normal"); err != nil {
		return f, err
	}
	n, err := t.triple(false)
	if err != nil {
		return f, err
	}
	f.n = n
	if err := t.expect("outer", "loop"); err != nil {
		return f, err
	}
	for i := range 3 {
		if err := t.expect("vertex"); err != nil {
			return f, err
		}
		p, err := t.triple(true)
		if err != nil {
			return f, err
		}
		f.p[i] = p
	}
	return f, t.expect("endloop", "endfacet")
}
