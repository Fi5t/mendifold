package test_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

type point [3]float32
type triangle [3]point

var corners = [...]point{{1, 2, 3}, {3, 2, 3}, {1, 5, 3}, {1, 2, 7}, {5, 2, 3}}

func ascii(faces ...string) []byte {
	var b bytes.Buffer
	b.WriteString("solid test\n")
	for _, face := range faces {
		b.WriteString("facet normal 0 0 0\nouter loop\n")
		for _, index := range face {
			p := corners[index-'0']
			fmt.Fprintf(&b, "vertex %g %g %g\n", p[0], p[1], p[2])
		}
		b.WriteString("endloop\nendfacet\n")
	}
	b.WriteString("endsolid test\n")
	return b.Bytes()
}

func checkASCII(t *testing.T, data []byte) {
	t.Helper()
	fields := strings.Fields(string(data))
	if len(fields) == 0 || fields[0] != "solid" {
		t.Fatal("default repair did not preserve ASCII")
	}
	faces := make([]triangle, 4)
	n := 0
	for i, token := range fields {
		if token != "vertex" {
			continue
		}
		if i+3 >= len(fields) || n >= 12 {
			t.Fatalf("unexpected vertex at token %d", i)
		}
		p := &faces[n/3][n%3]
		if _, err := fmt.Sscan(strings.Join(fields[i+1:i+4], " "), &p[0], &p[1], &p[2]); err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 12 {
		t.Fatalf("expected 12 ASCII vertex records, got %d", n)
	}
	checkCorners(t, faces)
}

func checkCorners(t *testing.T, faces []triangle) {
	t.Helper()
	a, b, c, d := corners[0], corners[1], corners[2], corners[3]
	want := []triangle{{a, c, b}, {a, b, d}, {b, c, d}, {c, a, d}}
	if retained(faces, want) != 4 {
		t.Errorf("unexpected oriented tetrahedron: %v", faces)
	}
}

// Count exact oriented matches independently of record order or starting corner.
func retained(source, output []triangle) int {
	seen := make(map[triangle]bool, len(source))
	for _, f := range source {
		seen[f] = true
	}
	n := 0
	for _, f := range output {
		if seen[f] || seen[triangle{f[1], f[2], f[0]}] || seen[triangle{f[2], f[0], f[1]}] {
			n++
		}
	}
	return n
}

// Count both directions in the binary records and group overused edges by shared endpoints.
func checkBinary(t *testing.T, data []byte, count, twice, four, areas int) []triangle {
	t.Helper()
	if len(data) != 84+50*count || binary.LittleEndian.Uint32(data[80:]) != uint32(count) {
		t.Fatalf("%d bytes, expected a complete %d-triangle binary STL", len(data), count)
	}
	faces := make([]triangle, count)
	uses := make(map[[2]point]int)
	for i := range faces {
		if _, err := binary.Decode(data[84+50*i+12:], binary.LittleEndian, &faces[i]); err != nil {
			t.Fatal(err)
		}
		for j, a := range faces[i] {
			b := faces[i][(j+1)%3]
			uses[[2]point{a, b}]++
		}
	}
	adj := make(map[point][]point)
	var directions [3]int
	for e, n := range uses {
		a, b := e[0], e[1]
		reverse := uses[[2]point{b, a}]
		if a == b || reverse != n || n > 2 {
			t.Fatalf("unexpected edge %v with %d forward and %d reverse uses", e, n, reverse)
		}
		directions[n]++
		if n == 2 {
			adj[a] = append(adj[a], b)
		}
	}
	if directions[1] != 2*twice || directions[2] != 2*four {
		t.Fatalf("two/four-use edges: got %d/%d, want %d/%d", directions[1]/2, directions[2]/2, twice, four)
	}
	var visit func(point)
	visit = func(p point) {
		next := adj[p]
		delete(adj, p)
		for _, q := range next {
			visit(q)
		}
	}
	groups := 0
	for p := range adj {
		groups++
		visit(p)
	}
	if groups != areas {
		t.Errorf("overused edge groups: got %d, want %d", groups, areas)
	}
	return faces
}
