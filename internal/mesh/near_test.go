package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"reflect"
	"slices"
	"testing"
)

// Exhaustive reference on decoded records. Derive IDs, collinearity and
// incidence independently, with rational arithmetic even for the easy cases.
func nearOracle(fs []facet) ([]point, int, [][2]int) {
	var points []point
	ids := map[point]int{}
	uses := map[[2]int]int{}
	delta := func(a, b float64) *big.Rat {
		return new(big.Rat).Sub(new(big.Rat).SetFloat64(a), new(big.Rat).SetFloat64(b))
	}
	for _, f := range fs {
		var face [3]int
		var u, v [3]*big.Rat
		for i, p := range f.p {
			if _, ok := ids[p]; !ok {
				ids[p] = len(points)
				points = append(points, p)
			}
			face[i] = ids[p]
			u[i] = delta(f.p[1][i], f.p[0][i])
			v[i] = delta(f.p[2][i], f.p[0][i])
		}
		flat := true
		for i := range 3 {
			j := (i + 1) % 3
			if new(big.Rat).Mul(u[i], v[j]).Cmp(new(big.Rat).Mul(u[j], v[i])) != 0 {
				flat = false
			}
		}
		if !flat {
			slices.Sort(face[:])
			uses[[2]int{face[0], face[1]}]++
			uses[[2]int{face[1], face[2]}]++
			uses[[2]int{face[0], face[2]}]++
		}
	}
	squared := func(i, j int) *big.Rat {
		d := new(big.Rat)
		for k := range 3 {
			x := delta(points[i][k], points[j][k])
			d.Add(d, x.Mul(x, x))
		}
		return d
	}
	scales := make([]*big.Rat, len(points))
	boundary := map[int]bool{}
	for e, n := range uses {
		d := squared(e[0], e[1])
		for _, i := range e {
			if n == 1 {
				boundary[i] = true
			}
			if scales[i] == nil || scales[i].Cmp(d) > 0 {
				scales[i] = d
			}
		}
	}
	var pairs [][2]int
	for i := range points {
		for j := i + 1; j < len(points); j++ {
			p := [2]int{i, j}
			if !boundary[i] || !boundary[j] || uses[p] != 0 {
				continue
			}
			d := new(big.Rat).Mul(squared(i, j), big.NewRat(1<<40, 1))
			if d.Sign() > 0 && d.Cmp(scales[i]) <= 0 && d.Cmp(scales[j]) <= 0 {
				pairs = append(pairs, p)
			}
		}
	}
	return points, len(boundary), pairs
}

func checkNear(t *testing.T, in Input) Proximity {
	t.Helper()
	before := slices.Clone(in.facets)
	points, n, pairs := nearOracle(before)
	got, err := in.NearVertices(t.Context())
	if err != nil || !slices.Equal(in.facets, before) {
		t.Fatalf("scan error %v or input changed", err)
	}
	if got.Threshold != 0x1p-20 || got.BoundaryVertices != n || got.Pairs != uint64(len(pairs)) || got.Examples == nil || len(got.Examples) != min(100, len(pairs)) {
		t.Fatalf("got %d boundary, %d pairs, %d examples, threshold %g; want %d boundary and %d pairs", got.BoundaryVertices, got.Pairs, len(got.Examples), got.Threshold, n, len(pairs))
	}
	for i, p := range got.Examples {
		want := pairs[i]
		if p.IDs != want || p.Points != [2]point{points[want[0]], points[want[1]]} {
			t.Fatalf("example %d = %+v, want IDs %v", i, p, want)
		}
		for _, x := range []*float64{p.Distance, p.Scale, p.Ratio} {
			if x != nil && !(*x > 0 && *x <= math.MaxFloat64) {
				t.Fatalf("invalid measurement %g", *x)
			}
		}
	}
	if _, err := json.Marshal(got); err != nil {
		t.Fatal(err)
	}
	return got
}

func nearGap(x, y, length float64) []triangle {
	return []triangle{
		{{x}, {x, length}, {x, 0, length}},
		{{y}, {y, -length}, {y, 0, -length}},
	}
}

func TestNearThreshold(t *testing.T) {
	const threshold = 0x1p-20
	for _, l := range []float64{0x1p-600, 1, 0x1p600, 0x1p-1054, math.MaxFloat64} {
		tie := l * threshold
		for _, gap := range []float64{0, tie / 2, math.Nextafter(tie, 0), tie, math.Nextafter(tie, math.Inf(1)), 2 * tie} {
			got := checkNear(t, Input{facets: toFacets(nearGap(0, gap, l))})
			if gap > 0 && gap <= tie {
				p := got.Examples[0]
				if p.Distance == nil || *p.Distance != gap || p.Scale == nil || *p.Scale != l || p.Ratio == nil || *p.Ratio != gap/l {
					t.Errorf("wrong measurements at length %g, gap %g", l, gap)
				}
			} else if got.Pairs != 0 {
				t.Errorf("unexpected pair at length %g, gap %g", l, gap)
			}
		}
	}
	// Rounded subtraction gives exactly the tie on either side.
	for _, x := range []float64{-0x1p-100, 0x1p-100} {
		checkNear(t, Input{facets: toFacets(nearGap(x, threshold, 1))})
	}
	fs := nearGap(0, threshold, 1)
	fs[1][0][1] = math.SmallestNonzeroFloat64 // extra squared term strictly exceeds tie
	if checkNear(t, Input{facets: toFacets(fs)}).Pairs != 0 {
		t.Fatal("rounded away orthogonal term")
	}
}

func TestNearMeasurements(t *testing.T) {
	m := math.MaxFloat64
	fs := []triangle{
		{{m}, {-m}, {-m, m}},
		{{m, 1}, {-m, -m}, {-m, 0, m}},
	}
	p := checkNear(t, Input{facets: toFacets(fs)}).Examples[0]
	if p.Scale != nil || p.Distance == nil || *p.Distance != 1 || p.Ratio == nil || *p.Ratio != 0.5/m {
		t.Fatalf("overflowing scale: %+v", p)
	}
	p = checkNear(t, Input{facets: toFacets(nearGap(0, math.SmallestNonzeroFloat64, m))}).Examples[0]
	if p.Scale == nil || *p.Scale != m || p.Distance == nil || *p.Distance != math.SmallestNonzeroFloat64 || p.Ratio != nil {
		t.Fatalf("underflowing ratio: %+v", p)
	}
	// Distance/S rounds to zero for S=4 but to the smallest positive
	// double for S=4-tiny, even though both scales round to 4.
	const tiny = math.SmallestNonzeroFloat64
	for _, x := range []float64{0, tiny} {
		fs = []triangle{
			{{x}, {4}, {x, 6}},
			{{x + 2*tiny}, {-5}, {x + 2*tiny, -6}},
		}
		p = checkNear(t, Input{facets: toFacets(fs)}).Examples[0]
		if x == 0 && p.Ratio != nil || x != 0 && (p.Ratio == nil || *p.Ratio != tiny) {
			t.Fatalf("wrong ratio at half-subnormal boundary for x=%g", x)
		}
	}
}

func TestNearTopology(t *testing.T) {
	fs := nearGap(0, 0x1p-21, 1)
	flat := triangle{{0x1p-22}, fs[0][0], fs[1][0]}
	checkNear(t, Input{facets: toFacets([]triangle{flat})})
	if got := checkNear(t, Input{facets: toFacets(append([]triangle{flat}, fs...))}); got.Pairs != 1 || got.BoundaryVertices != 6 {
		t.Fatal(got)
	}
	// A short interior edge at the first endpoint rules out the gap.
	fs[0][1] = point{0, 0.25}
	fs = append(fs, triangle{fs[0][1], {}, {0, -1}})
	if got := checkNear(t, Input{facets: toFacets(fs)}); got.Pairs != 0 {
		t.Fatal(got)
	}
	checkNear(t, Input{facets: toFacets([]triangle{{{}, {0x1p-50}, {0, 1}}})})
	checkNear(t, Input{facets: toFacets([]triangle{{{}, {math.SmallestNonzeroFloat64}, {0, 1}}})})
	checkNear(t, Input{facets: toFacets(append(baseTetra(), fs[1]))})
	checkNear(t, Input{facets: toFacets(append(fs, fs...))})
	// Two boundary points on one component, opposite a shared edge.
	joined := []triangle{{{}, {0, 1}, {0, 0, 1}}, {{0x1p-21}, {0, 0, 1}, {0, 1}}}
	if got := checkNear(t, Input{facets: toFacets(joined)}); got.Pairs != 1 {
		t.Fatal(got)
	}
}

func TestNearPartition(t *testing.T) {
	for _, x := range []float64{0, 1, -1, 128} {
		fs := nearGap(x-0x1p-22, x+0x1p-22, 1)
		for i := -12; i <= 12; i++ {
			if i == 0 {
				continue
			}
			a := float64(i)*4 + x
			fs = append(fs, triangle{{a}, {a, 1}, {a, 0, 1}})
		}
		for range 2 {
			got := checkNear(t, Input{facets: toFacets(fs)})
			if got.Pairs != 1 || got.Examples[0].Points[0][0]+got.Examples[0].Points[1][0] != 2*x {
				t.Fatal(got)
			}
			slices.Reverse(fs)
			fs = append(fs, triangle{{1e180}, {1e180, 1}, {1e180, 0, 1}})
		}
	}
}

func TestNearOblique(t *testing.T) {
	// A 3-4-5 gap at the threshold, with both longer and shorter
	// edges in the other coordinate planes and several tree levels.
	for _, unit := range []float64{0x1p-600, 1, 0x1p600} {
		var fs []triangle
		for i := range 10 {
			y := float64(i) * 32 * unit
			b := 3 * unit * 0x1p-20
			if i%2 == 0 {
				b = math.Nextafter(b, math.Inf(1))
			}
			z := 4 * unit * 0x1p-20
			fs = append(fs,
				triangle{{0, y}, {0, y + 5*unit}, {0, y, 6 * unit}},
				triangle{{b, y, z}, {b, y - 7*unit, z}, {b, y, z - 8*unit}},
			)
		}
		got := checkNear(t, Input{facets: toFacets(fs)})
		if got.Pairs != 5 {
			t.Fatalf("unit %g: got %d pairs", unit, got.Pairs)
		}
		for _, p := range got.Examples {
			if p.Ratio == nil || *p.Ratio != 0x1p-20 || p.Scale == nil || *p.Scale != 5*unit {
				t.Fatalf("wrong diagonal measurements at %g", unit)
			}
		}
	}
}

func TestNearSeamAndSlot(t *testing.T) {
	// Identical decoded geometry admits either intent. Subdividing one
	// side shortens both endpoint scales enough to miss both pairs.
	const gap = 0x1.8p-21
	fs := []triangle{{{}, {0, 1}, {-1}}, {{gap}, {gap, 1}, {1 + gap}}}
	for _, intent := range []string{"seam", "slot"} {
		t.Run(intent, func(t *testing.T) {
			if got := checkNear(t, Input{facets: toFacets(fs)}); got.Pairs != 2 {
				t.Fatal(got)
			}
		})
	}
	fs[1][1] = point{gap, .5}
	fs = append(fs, triangle{{gap, .5}, {gap, 1}, {1 + gap}})
	if got := checkNear(t, Input{facets: toFacets(fs)}); got.Pairs != 0 {
		t.Fatal(got)
	}
}

func TestNearEncoding(t *testing.T) {
	fs := nearGap(1, 1+0x1p-25, 1)
	for i, data := range [][]byte{asciiFixture(fs), binaryFixture(fs)} {
		in, err := Parse(t.Context(), data)
		if err != nil {
			t.Fatal(err)
		}
		if got := checkNear(t, in); got.Pairs != uint64(1-i) || got.BoundaryVertices != 6-i {
			t.Fatal(got)
		}
	}
}

func nearCloud(n int, spacing float64) Input {
	fs := make([]facet, n)
	for i := range fs {
		x := float64(n-i) * spacing
		fs[i].p = triangle{{x}, {x, 1}, {x, 0, 1}}
	}
	return Input{facets: fs}
}

func TestNearDense(t *testing.T) {
	checkNear(t, nearCloud(11, 0x1p-25)) // unequal tree depths
	in := nearCloud(17, 0x1p-25)
	got := checkNear(t, in)
	if got.Pairs != 3*136 || !reflect.DeepEqual(got, checkNear(t, in)) {
		t.Fatal("wrong or unstable dense result")
	}
	// Cancel before work, in topology, scale, index, and after hits.
	for _, n := range []int{1, 5, 110, 250, 800} {
		ctx := cancelAfter(t, n)
		p, err := in.NearVertices(ctx)
		if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(p, Proximity{}) {
			t.Fatalf("cancel: %+v %v", p, err)
		}
	}
	p, err := in.nearVertices(t.Context(), 200)
	if !errors.Is(err, errNearWorkLimit) || !reflect.DeepEqual(p, Proximity{}) {
		t.Fatalf("limit: %+v %v", p, err)
	}
}

func TestNearCancelAtEveryCheckpoint(t *testing.T) {
	// Include the exact fallback, measurement pass and final return.
	in := Input{facets: toFacets(nearGap(0, 0x1p-20, 1))}
	for n := 1; n <= 256; n++ {
		p, err := in.NearVertices(cancelAfter(t, n))
		if err == nil && p.Pairs == 1 {
			return
		}
		if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(p, Proximity{}) {
			t.Fatalf("checkpoint %d: %+v, %v", n, p, err)
		}
	}
	t.Fatal("small scan never completed")
}

func TestNearBudgetIncludesExclusions(t *testing.T) {
	// One root visit plus three leaf pairs (all adjacent).
	in := nearCloud(1, 1)
	if got, err := in.nearVertices(t.Context(), 3); err == nil || !reflect.DeepEqual(got, Proximity{}) {
		t.Fatalf("partial report: %+v, %v", got, err)
	}
	got, err := in.nearVertices(t.Context(), 4)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil || string(raw) != `{"threshold":9.5367431640625e-7,"boundary_vertices":3,"pairs":0,"examples":[]}` {
		t.Fatalf("empty report: %s, %v", raw, err)
	}
}
