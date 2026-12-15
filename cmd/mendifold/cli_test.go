package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testPoint = [3]float64
type testFace = [3]testPoint

func tetra(a, b, c, d testPoint) []testFace {
	return []testFace{{a, c, b}, {a, b, d}, {b, c, d}, {c, a, d}}
}

func baseTetra() []testFace {
	return tetra(testPoint{}, testPoint{1, 0, 0}, testPoint{0, 1, 0}, testPoint{0, 0, 1})
}

func asciiFixture(faces []testFace) []byte {
	var b strings.Builder
	b.WriteString("solid mesh\r\n")
	for _, f := range faces {
		b.WriteString("facet normal 0 0 0\r\nouter loop\r\n")
		for _, p := range f {
			fmt.Fprintf(&b, "vertex %.17e %.17e %.17e\r\n", p[0], p[1], p[2])
		}
		b.WriteString("endloop\r\nendfacet\r\n")
	}
	b.WriteString("endsolid mesh\r\n")
	return []byte(b.String())
}

func binaryFixture(faces []testFace) []byte {
	b := make([]byte, 84+50*len(faces))
	copy(b, "solid misleading header")
	binary.LittleEndian.PutUint32(b[80:], uint32(len(faces)))
	for i, f := range faces {
		for j, p := range f {
			for k, v := range p {
				binary.LittleEndian.PutUint32(b[84+i*50+12+j*12+k*4:], math.Float32bits(float32(v)))
			}
		}
	}
	return b
}

func testFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

type response struct {
	Version int            `json:"schema_version"`
	Status  string         `json:"status"`
	Format  string         `json:"input_format"`
	Before  map[string]any `json:"before"`
	After   map[string]any `json:"after"`
	Output  *string        `json:"output"`
	Reason  *string        `json:"reason"`
}

func invoke(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func assessCommand(t *testing.T, want int, args ...string) response {
	t.Helper()
	code, out, errText := invoke(args...)
	if code != want || errText != "" {
		t.Fatalf("exit=%d want=%d stdout=%q stderr=%q", code, want, out, errText)
	}
	var r response
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.Version != 1 || !strings.HasSuffix(out, "\n") {
		t.Fatalf("expected JSON v1: %q (%v)", out, err)
	}
	return r
}

func counts(t *testing.T, a map[string]any, want map[string]int) {
	t.Helper()
	for key, n := range want {
		if a[key] != float64(n) {
			t.Errorf("%s = %v; want %d", key, a[key], n)
		}
	}
}

func TestInspectEncodingAndTopology(t *testing.T) {
	a, b, c, d := testPoint{}, testPoint{1}, testPoint{0, 1}, testPoint{0, 0, 1}
	base := tetra(a, b, c, d)
	inward := tetra(a, b, c, d)
	for i := range inward {
		inward[i][1], inward[i][2] = inward[i][2], inward[i][1]
	}
	openCube := append(
		[]testFace{{a, c, b}, {b, c, {1, 1, 0}}, {a, b, d}, {b, {1, 0, 1}, d}, {b, {1, 1, 0}, {1, 0, 1}}, {{1, 1, 0}, {1, 1, 1}, {1, 0, 1}}},
		[]testFace{{{1, 1, 0}, c, {1, 1, 1}}, {c, {0, 1, 1}, {1, 1, 1}}, {c, a, {0, 1, 1}}, {a, d, {0, 1, 1}}}...,
	)
	vertexContact := append(baseTetra(), tetra(a, testPoint{-1}, testPoint{0, -1}, testPoint{0, 0, -1})...)
	separate := append(baseTetra(), tetra(testPoint{2}, testPoint{3}, testPoint{2, 1}, testPoint{2, 0, 1})...)
	crossing := append(baseTetra(), tetra(testPoint{.2, .2, .2}, testPoint{1.2, .2, .2}, testPoint{.2, 1.2, .2}, testPoint{.2, .2, 1.2})...)
	fourUse := append(baseTetra(), tetra(a, b, testPoint{0, -1}, testPoint{0, 0, -1})...)
	for _, tc := range []struct {
		name, format string
		faces        []testFace
		exit         int
		want         map[string]int
	}{
		{"binary", "binary", base, 0, map[string]int{"triangles": 4, "vertices": 4, "stored_normal_mismatches": 4}},
		{"ascii", "ascii", base, 0, map[string]int{"triangles": 4, "vertices": 4, "stored_normal_mismatches": 4}},
		{"whole shell reversed", "ascii", inward, 0, map[string]int{"inconsistent_winding_edges": 0, "stored_normal_mismatches": 4}},
		{"open cube", "ascii", openCube, 1, map[string]int{"boundary_edges": 4}},
		{"four uses", "binary", fourUse, 1, map[string]int{"overincident_edges": 1, "duplicate_faces": 0, "degenerate_faces": 0, "edge_connected_components": 1}},
		{"vertex contact", "binary", vertexContact, 0, map[string]int{"disconnected_vertex_links": 1, "edge_connected_components": 2}},
		{"separate", "ascii", separate, 0, map[string]int{"disconnected_vertex_links": 0, "edge_connected_components": 2}},
		{"crossing", "ascii", crossing, 0, map[string]int{"edge_connected_components": 2}},
		{"duplicate and degenerate", "ascii", append(baseTetra(), testFace{a, b, c}, testFace{a, b, {2}}), 1, map[string]int{"duplicate_faces": 1, "degenerate_faces": 1, "overincident_edges": 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := asciiFixture(tc.faces)
			if tc.format == "binary" {
				data = binaryFixture(tc.faces)
			}
			r := assessCommand(t, tc.exit, "inspect", "--json", testFile(t, "misleading.dat", data))
			status := "edge_valid"
			if tc.exit != 0 {
				status = "edge_invalid"
			}
			if r.Status != status || r.Format != tc.format || r.After != nil || r.Before["edge_valid"] != (tc.exit == 0) || r.Reason != nil || r.Output != nil {
				t.Fatalf("unexpected report: %+v", r)
			}
			counts(t, r.Before, tc.want)
		})
	}
}

func TestMalformedEncoding(t *testing.T) {
	b := binaryFixture(baseTetra())
	oversize := bytes.Clone(b)
	binary.LittleEndian.PutUint32(oversize[80:], ^uint32(0))
	nonfinite := baseTetra()
	nonfinite[0][0][0] = math.Inf(1)
	for name, data := range map[string][]byte{
		"truncated": b[:len(b)-1], "oversize": oversize, "trailing binary": append(bytes.Clone(b), 0),
		"incomplete ASCII": []byte("solid m\nfacet normal 1 0 0\nouter loop\nvertex 0 0 0\n"),
		"trailing ASCII":   append(asciiFixture(baseTetra()), 'x'),
		"empty binary":     binaryFixture(nil), "empty ASCII": asciiFixture(nil), "empty file": nil,
		"nonfinite binary": binaryFixture(nonfinite), "nonfinite ASCII": asciiFixture(nonfinite),
	} {
		t.Run(name, func(t *testing.T) {
			in := testFile(t, "input.stl", data)
			code, out, errText := invoke("inspect", "--json", in)
			if code != 2 || out != "" || !strings.Contains(errText, "malformed STL") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out, errText)
			}
		})
	}
}

func TestEmptyPositionalPath(t *testing.T) {
	input := testFile(t, "valid.stl", asciiFixture(baseTetra()))
	for _, command := range []string{"inspect", "repair"} {
		for _, tc := range []struct {
			name string
			args []string
		}{
			{"leading", []string{"", input}},
			{"trailing", []string{input, ""}},
			{"leading after separator", []string{"--", "", input}},
			{"trailing after separator", []string{"--", input, ""}},
		} {
			t.Run(command+"/"+tc.name, func(t *testing.T) {
				args := []string{command, "--json"}
				out := filepath.Join(t.TempDir(), "output.stl")
				if command == "repair" {
					args = append(args, "--output", out)
				}
				exit, stdout, stderr := invoke(append(args, tc.args...)...)
				if exit != 2 || stdout != "" || stderr == "" {
					t.Errorf("exit=%d stdout=%q stderr=%q", exit, stdout, stderr)
				}
				if command == "repair" {
					requireAbsent(t, out)
				}
			})
		}
	}
}

func TestValidPathAfterSeparator(t *testing.T) {
	input := testFile(t, "valid.stl", asciiFixture(baseTetra()))
	out := filepath.Join(t.TempDir(), "output.stl")
	assessCommand(t, 0, "repair", "--format=binary", "--output", out, "--json", "--", input)
	if r := assessCommand(t, 0, "inspect", "--json", "--", out); r.Format != "binary" {
		t.Fatalf("expected binary output, got %q", r.Format)
	}
}
