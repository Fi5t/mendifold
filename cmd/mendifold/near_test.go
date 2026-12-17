package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNearVerticesOptIn(t *testing.T) {
	const gap = 0x1p-20
	path := testFile(t, "slot.stl", asciiFixture([]testFace{{{}, {1}, {0, 1}}, {{0, 0, gap}, {-1, 0, gap}, {0, -1, gap}}}))
	for _, args := range [][]string{{"inspect", "--near-vertices=1", path}, {"inspect", "--near-vertices", "--near-vertices", path}, {"repair", "--near-vertices", "--output", "unused", path}} {
		code, out, stderr := invoke(args...)
		if code != 2 || out != "" || !strings.Contains(stderr, "--near-vertices") {
			t.Fatal(args, code, out, stderr)
		}
	}
	for _, flags := range [][]string{nil, {"--deep"}, {"--independent-solids"}} {
		args := append([]string{"inspect", "--json", path}, flags...)
		code, old, stderr := invoke(args...)
		if code != 1 || stderr != "" || strings.Contains(old, "near_vertices") {
			t.Fatal(code, old, stderr)
		}
		code, out, stderr := invoke(append(args, "--near-vertices")...)
		var got struct {
			Version int `json:"schema_version"`
			Near    struct {
				Threshold float64
				Boundary  int `json:"boundary_vertices"`
				Pairs     int
				Examples  []struct {
					IDs                    [2]int
					Distance, Scale, Ratio float64
				}
			} `json:"near_vertices"`
		}
		if code != 1 || stderr != "" || json.Unmarshal([]byte(out), &got) != nil || got.Version != 5 || got.Near.Threshold != gap || got.Near.Boundary != 6 || got.Near.Pairs != 1 || len(got.Near.Examples) != 1 {
			t.Fatal(args, code, out, stderr)
		}
		e := got.Near.Examples[0]
		if e.IDs != [2]int{0, 3} || e.Distance != gap || e.Scale != 1 || e.Ratio != gap {
			t.Fatal(out)
		}
		for _, key := range []string{"intersections", "shells"} {
			if strings.Contains(old, key) != strings.Contains(out, key) {
				t.Fatal(out)
			}
		}
	}
	code, out, stderr := invoke("inspect", "--near-vertices", path)
	if code != 1 || stderr != "" || !strings.Contains(out, "Nearby boundary vertex pairs: 1") || !strings.Contains(out, "advisory") || !strings.Contains(out, "0 and 3") {
		t.Fatal(code, out, stderr)
	}
}
