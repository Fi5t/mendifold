package mesh

import (
	"reflect"
	"testing"
)

// Reversing one cap per shell makes the repair orient each before
// splitting their shared four-use edge. A closed obstacle clears the
// source fan but crosses its replacement at the positive Y midpoint.
func contactFixture() []testFace {
	a, b := point{}, point{16, 0, 0}
	var faces []testFace
	for _, y := range []float64{1, -1} {
		c, d := point{0, y, 1}, point{0, y, -1}
		faces = append(faces, testFace{a, b, c}, testFace{b, a, d}, testFace{b, c, d}, testFace{c, d, a})
	}
	return append(faces, tetra(point{4, 1.5e-6, -1e-6}, point{12, 1.5e-6, -1e-6}, point{8, 1.5e-6, 1e-6}, point{8, 3e-6, 0})...)
}

func TestContactGuidance(t *testing.T) {
	faces := contactFixture()
	for i, f := range faces {
		for j, g := range faces[:i] {
			if forbiddenContact(f, g) {
				t.Fatalf("input faces %d and %d already intersect", i, j)
			}
		}
	}
	var want []Location
	for _, i := range []int{0, 1, 11} {
		kind := "region"
		if i == 11 {
			kind = "face"
		}
		want = append(want, Location{kind, i, [][]float64{faces[i][0][:], faces[i][1][:], faces[i][2][:]}})
	}
	for _, err := range guidanceErrors(t, faces, "") {
		requireGuidance(t, err, "verify", "forbidden_contact", want, "approximate", "source", "11", "separate")
	}
}

// Model two replacement participants. The first retains two split points, but
// a third edit to the same parent belongs only to a different descendant.
func TestGuidancePairedAncestry(t *testing.T) {
	input := toFacets(contactFixture())
	p, q, r := point{8, -2e-6, 0}, point{8, -.5, .5}, point{8, 2e-6, 0}
	plan := candidate{
		facets:      []facet{{p: triangle{p, q, {16}}}, {p: triangle{r, {0, 1, -1}, {16}}}},
		source:      []int{4, 1},
		replacement: []bool{true, true},
		ledger: editLedger{Splits: []splitRecord{
			{Pair: [2]int{4, 5}, Encoded: p},
			{Pair: [2]int{6, 4}, Encoded: q},
			{Pair: [2]int{4, 7}, Encoded: point{9}},
			{Pair: [2]int{0, 1}, Encoded: r},
		}},
	}
	got := plan.sourceLocations(input, 0, 1)
	var want []Location
	for _, i := range []int{4, 5, 6, 1, 0} {
		face := input[i].p
		want = append(want, Location{"region", i, [][]float64{face[0][:], face[1][:], face[2][:]}})
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected split ancestry %v, want %v", got, want)
	}
}
