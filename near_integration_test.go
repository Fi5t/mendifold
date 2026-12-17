package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const nearThreshold = 0x1p-20

func nearInput(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.stl")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Compare the complete wire objects, including zero IDs, XYZ tuple lengths
// and empty arrays. No engine types or distance calculations in the oracle.
func nearExample(i, j int, p, q solidPoint, distance, scale, ratio any) map[string]any {
	return map[string]any{
		"ids": [2]int{i, j}, "points": [2]solidPoint{p, q},
		"distance": distance, "scale": scale, "ratio": ratio,
	}
}

func nearReport(boundary, count int, examples ...map[string]any) map[string]any {
	if examples == nil {
		examples = []map[string]any{}
	}
	return map[string]any{"threshold": nearThreshold, "boundary_vertices": boundary, "pairs": count, "examples": examples}
}

func TestNearIntegration(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "mendifold.exe")
	if output, err := exec.Command("go", "build", "-mod=readonly", "-o", cli, "./cmd/mendifold").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	t.Run("schemas", func(t *testing.T) { nearSchemas(t, cli) })
	t.Run("threshold", func(t *testing.T) { nearThresholds(t, cli) })
	t.Run("topology", func(t *testing.T) { nearTopology(t, cli) })
	t.Run("labels", func(t *testing.T) { nearLabels(t, cli) })
	t.Run("encoding", func(t *testing.T) { nearEncoding(t, cli) })
	t.Run("dense", func(t *testing.T) { nearDense(t, cli) })
	t.Run("incomplete", func(t *testing.T) { nearIncomplete(t, cli) })
	t.Run("documents", func(t *testing.T) { nearDocuments(t, cli) })
}

func nearSchemas(t *testing.T, cli string) {
	p, q := solidPoint{}, solidPoint{nearThreshold}
	path := nearInput(t, solidSTL([]solidFacet{{p, {-1}, {0, 1}}, {q, {2}, {nearThreshold, -1}}}))
	for _, arg := range []string{"--near-vertices=", "--near-vertices=false", "--near-vertices=1"} {
		guidanceCLI(t, cli, 2, "inspect", "--json", arg, path)
	}
	for _, tc := range []struct {
		version int
		flags   []string
	}{
		{1, nil}, {2, []string{"--deep"}}, {3, []string{"--independent-solids"}}, {3, []string{"--deep", "--independent-solids"}},
	} {
		want := map[string]any{
			"schema_version": tc.version, "status": "edge_invalid", "input_format": "ascii",
			"before": map[string]any{
				"edge_valid": false, "triangles": 2, "vertices": 6, "boundary_edges": 6, "edge_connected_components": 2,
				"overincident_edges": 0, "inconsistent_winding_edges": 0, "duplicate_faces": 0,
				"degenerate_faces": 0, "disconnected_vertex_links": 0, "stored_normal_mismatches": 2,
			},
			"after": nil, "output": nil, "reason": nil,
		}
		legacy := solidInspect(t, cli, path, 1, tc.flags...)
		if tc.version >= 2 {
			want["intersections"] = map[string]any{"pairs": 0, "faces": 0, "examples": []any{}}
		}
		if tc.version == 3 {
			checkShells(t, "legacy", legacy, []shellWant{{"indeterminate", []int{0}}, {"indeterminate", []int{1}}})
			want["shells"] = legacy["shells"]
		}
		checkSolidJSON(t, "legacy", legacy, want)
		want["schema_version"] = 5
		want["near_vertices"] = nearReport(6, 1, nearExample(0, 3, p, q, nearThreshold, 1, nearThreshold))
		checkSolidJSON(t, "v5", solidInspect(t, cli, path, 1, append(tc.flags, "--near-vertices")...), want)
	}
}

func nearCLI(t *testing.T, cli, data string, exit int, want map[string]any) {
	t.Helper()
	got := solidInspect(t, cli, nearInput(t, data), exit, "--near-vertices")
	checkSolidJSON(t, "schema", got["schema_version"], 5)
	checkSolidJSON(t, "CLI proximity", got["near_vertices"], want)
}

func nearDesktop(t *testing.T, app *App, job string, doc *Document, want map[string]any) {
	t.Helper()
	before := solidJSON(t, doc)
	got, err := app.ScanNear(job, doc.ID)
	if err != nil || got == nil {
		t.Fatalf("ScanNear(%q, %q) = %+v, %v", job, doc.ID, got, err)
	}
	checkSolidJSON(t, "ScanNear", guidanceObject(t, solidJSON(t, got)), map[string]any{"document": doc.ID, "near_vertices": want})
	if !bytes.Equal(before, solidJSON(t, doc)) {
		t.Fatalf("scan changed document %q", doc.ID)
	}
	for _, pair := range got.NearVertices.Examples {
		for i, id := range pair.IDs {
			if id < 0 || id >= len(doc.Mesh.Points) {
				t.Fatalf("point ID %d outside document %q", id, doc.ID)
			}
			checkSolidJSON(t, "View.Points", doc.Mesh.Points[id], pair.Points[i])
		}
	}
}

func nearBoth(t *testing.T, cli, data string, want map[string]any) *Document {
	t.Helper()
	nearCLI(t, cli, data, 1, want)
	app := NewApp()
	doc := scanImport(t, app, "load", data)
	nearDesktop(t, app, "scan", doc, want)
	return doc
}

// NV1. Only the CLI accepts the entire scale range. The two triangles
// extend in opposite directions, leaving just their tips in range.
func nearThresholds(t *testing.T, cli string) {
	for _, exponent := range []int{-600, 0, 600} {
		l := math.Ldexp(1, exponent)
		for _, tc := range []struct {
			name    string
			ratio   float64
			include bool
		}{
			{"half", 0x1p-21, true}, {"equal", nearThreshold, true},
			{"next", math.Nextafter(nearThreshold, 1), false}, {"double", 0x1p-19, false},
		} {
			t.Run(fmt.Sprintf("2^%d/%s", exponent, tc.name), func(t *testing.T) {
				d := l * tc.ratio
				p, q := solidPoint{}, solidPoint{0, 0, d}
				data := solidSTL([]solidFacet{{p, {l}, {0, l}}, {q, {-l, 0, d}, {0, -l, d}}})
				want := nearReport(6, 0)
				if tc.include {
					want = nearReport(6, 1, nearExample(0, 3, p, q, d, l, tc.ratio))
				}
				if exponent == 0 {
					nearBoth(t, cli, data, want)
				} else {
					nearCLI(t, cli, data, 1, want)
				}
			})
		}
	}

	// L = 2^1024 cannot be represented, but d and d/L can.
	const h, d = 0x1p1023, 0x1p1004
	p, q := solidPoint{-h, -h}, solidPoint{-h, -h, d}
	large := []solidFacet{{p, {h, -h}, {h}}, {q, {-h, h, d}, {0, h, d}}}
	nearCLI(t, cli, solidSTL(large), 1, nearReport(6, 1, nearExample(0, 3, p, q, d, nil, nearThreshold)))

	// Conversely a positive subnormal distance survives even if d/L rounds to zero.
	p, q = solidPoint{}, solidPoint{0, 0, math.SmallestNonzeroFloat64}
	tiny := []solidFacet{{p, {4}, {0, 4}}, {q, {-4}, {0, -4}}}
	nearBoth(t, cli, solidSTL(tiny), nearReport(6, 1, nearExample(0, 3, p, q, q[2], 4, nil)))
}

func nearTopology(t *testing.T, cli string) {
	const u = 0x1p-23
	p, q := solidPoint{}, solidPoint{3 * u, 4 * u}
	left, right := solidFacet{p, {-1}, {0, -1}}, solidFacet{q, {2}, {0, 2}}
	nearBoth(t, cli, solidSTL([]solidFacet{left, right}), nearReport(6, 1, nearExample(0, 3, p, q, 5*u, 1, 5*u)))

	// NV2. Cross the origin, reverse the records and prepend a remote
	// component and a flat. The flat allocates IDs but its p-q edge and
	// the even closer flat-only midpoint must not participate.
	for _, f := range []*solidFacet{&left, &right} {
		for i := range f {
			f[i][0] -= 1.5 * u
			f[i][1] -= 2 * u
		}
	}
	p, q = left[0], right[0]
	remote := solidFacet{{1e30}, {1e30, 1}, {1e30, 0, 1}}
	flat := solidFacet{{}, q, p}
	nearBoth(t, cli, solidSTL([]solidFacet{remote, flat, right, left}), nearReport(9, 1, nearExample(4, 5, q, p, 5*u, 1, 5*u)))

	// The short diagonal of the first two triangles has two uses.
	// All boundary edges from p are longer than 1. Without the diagonal
	// both gaps would pass, and the reported scale would be wrong.
	p = solidPoint{}
	for _, gap := range []float64{u, 2 * u} {
		q = solidPoint{0, 0, gap}
		faces := []solidFacet{{p, {0.125}, {0, 2}}, {{0.125}, p, {0, -2}}, {q, {-1}, {0, 0, 2}}}
		want := nearReport(7, 0)
		if gap == u {
			want = nearReport(7, 1, nearExample(0, 4, p, q, u, 0.125, nearThreshold))
		}
		nearBoth(t, cli, solidSTL(faces), want)
	}
	// A repeated tip is one ID. A neighboring tip on a short edge is adjacent.
	nearBoth(t, cli, solidSTL([]solidFacet{{p, {u}, {0, 1}}, {p, {-1}, {0, -1}}}), nearReport(5, 0))
}

// NV3. Each lip has three labeled seam sites at y=0,1,2. On the
// mismatched lip y=1 is inside an edge, so no vertex pair can mark it.
func nearLabels(t *testing.T, cli string) {
	const gap = 0x1p-22
	lip := func(x, outer float64, ys ...float64) []solidFacet {
		var faces []solidFacet
		for i := 1; i < len(ys); i++ {
			faces = append(faces, solidFacet{{x, ys[i-1]}, {x, ys[i]}, {outer, 1}})
		}
		return faces
	}
	left := lip(0, -2, 0, 1, 2)
	matched := solidSTL(append(left, lip(gap, 2, 0, 1, 2)...))
	mismatched := solidSTL(append(left, lip(gap, 2, 0, 0.5, 1.5, 2)...))
	at := func(i, j int, y, l float64) map[string]any {
		return nearExample(i, j, solidPoint{0, y}, solidPoint{gap, y}, gap, l, gap/l)
	}
	all := nearReport(8, 3, at(0, 4, 0, 1), at(1, 5, 1, 1), at(3, 7, 2, 1))
	ends := nearReport(9, 2, at(0, 4, 0, 0.5), at(3, 8, 2, 0.5))
	for _, label := range []string{"seam", "intentional-slot"} {
		t.Run(label, func(t *testing.T) {
			doc := nearBoth(t, cli, matched, all)
			checkSolidJSON(t, "component IDs", doc.Mesh.ComponentIDs, []int{0, 0, 1, 1})
		})
	}
	t.Run("unequal-tessellation", func(t *testing.T) {
		doc := nearBoth(t, cli, mismatched, ends)
		checkSolidJSON(t, "component IDs", doc.Mesh.ComponentIDs, []int{0, 0, 1, 1, 1})
	})
}

// NV4. The same coordinates are two boundary points in ASCII and a
// single shared ID in binary32. Test conversion on closed shells so that
// ordinary repair reaches the merge guard instead of refusing an opening.
func nearEncoding(t *testing.T, cli string) {
	const d = 0x1p-25
	p, q := solidPoint{1}, solidPoint{1 + d}
	faces := []solidFacet{{p, {}, {1, 1}}, {q, {3}, {1 + d, -1}}}
	nearBoth(t, cli, solidSTL(faces), nearReport(6, 1, nearExample(0, 3, p, q, d, 1, d)))
	nearBoth(t, cli, string(holeBinary(faces)), nearReport(5, 0))

	closed := solidSTL(append(solidTetra(solidPoint{}, 1, false), solidTetra(q, 1, false)...))
	app := NewApp()
	src := scanImport(t, app, "load", closed)
	nearDesktop(t, app, "closed", src, nearReport(0, 0))
	nearCLI(t, cli, closed, 0, nearReport(0, 0))
	dest := filepath.Join(t.TempDir(), "refused.stl")
	args := []string{"repair", "--json", "--format", "binary", "--output", dest, nearInput(t, closed)}
	plain := guidanceObject(t, []byte(guidanceCLI(t, cli, 3, args...)))
	guided := guidanceObject(t, []byte(guidanceCLI(t, cli, 3, append(args, "--guidance")...)))
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no publication, stat: %v", err)
	}
	result, err := app.PreviewGuided("merge", src.ID, "binary")
	if err != nil || result == nil || result.Source != src.ID || result.Candidate != nil || result.Refusal == nil || result.Refusal.Cause != "vertex_merge" {
		t.Fatalf("expected vertex_merge without preview, got %+v, %v", result, err)
	}
	want := map[string]any{
		"schema_version": 1, "input_format": "ascii", "status": "unresolved",
		"before": src.Mesh.Assessment, "output": nil, "reason": result.Refusal.Error(),
		"after": map[string]any{
			"edge_valid": true, "triangles": 8, "vertices": 7, "boundary_edges": 0, "edge_connected_components": 2,
			"overincident_edges": 0, "inconsistent_winding_edges": 0, "duplicate_faces": 0,
			"degenerate_faces": 0, "disconnected_vertex_links": 1, "stored_normal_mismatches": 0,
		},
	}
	// Normalize structs into maps before comparing complete JSON objects.
	checkSolidJSON(t, "ordinary refusal", plain, guidanceObject(t, solidJSON(t, want)))
	want["schema_version"], want["refusal"] = 4, result.Refusal
	checkSolidJSON(t, "guided refusal", guided, guidanceObject(t, solidJSON(t, want)))
	holeUnsavable(t, app, src.ID)
}

// NV5. Three independent vertical columns. Reverse the height order
// so truncating a spatial traversal before sorting cannot pass.
func nearLayers(n int) []solidFacet {
	faces := make([]solidFacet, n)
	for i := range faces {
		z := float64(n-i) * 0x1p-36
		faces[i] = solidFacet{{0, 0, z}, {1, 0, z}, {0, 1, z}}
	}
	return faces
}

func nearDense(t *testing.T, cli string) {
	const n = 16
	faces := nearLayers(n)
	var examples []map[string]any
	for i := range 3 * n {
		for j := i + 3; j < 3*n; j += 3 {
			p, q := faces[i/3][i%3], faces[j/3][j%3]
			d := p[2] - q[2]
			examples = append(examples, nearExample(i, j, p, q, d, 1, d))
		}
	}
	want := nearReport(3*n, 3*n*(n-1)/2, examples[:100]...)
	data := solidSTL(faces)
	nearCLI(t, cli, data, 1, want)
	app := NewApp()
	src := scanImport(t, app, "load", data)
	nearDesktop(t, app, "first", src, want)
	// Cancel synchronously at the bridge's progress callback, without
	// racing a timer against work on this small fixture.
	canceled := false
	app.progress = func(job, stage string) {
		if job == "cancel" && stage != "" {
			canceled = true
			app.Cancel(job)
		}
	}
	if got, err := app.ScanNear("cancel", src.ID); !canceled || got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v, result = %+v, err = %v", canceled, got, err)
	}
	app.progress = func(string, string) { app.Cancel("cancel") }
	nearDesktop(t, app, "retry", src, want)
}

func nearIncomplete(t *testing.T, cli string) {
	// 3 * C(1200, 2) = 2,158,200 qualifying pairs alone exceed
	// the 2,000,000 work limit, regardless of traversal order.
	data := string(holeBinary(nearLayers(1200)))
	path := nearInput(t, data)
	msg := guidanceCLI(t, cli, 4, "inspect", "--json", "--near-vertices", path)
	if !strings.Contains(msg, "incomplete") || !strings.Contains(msg, "smaller") {
		t.Errorf("expected actionable incomplete scan diagnostic, got %q", msg)
	}
	// The same input still receives a complete ordinary edge assessment.
	if got := solidInspect(t, cli, path, 1); got["status"] != "edge_invalid" {
		t.Fatalf("ordinary inspection: %v", got)
	}
	app := NewApp()
	src := scanImport(t, app, "load", data)
	if got, err := app.ScanNear("limited", src.ID); got != nil || err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("expected incomplete error without a result, got %+v, %v", got, err)
	}
}

func nearDocuments(t *testing.T, cli string) {
	app := NewApp()
	reject := func(job, id string) {
		t.Helper()
		if got, err := app.ScanNear(job, id); err == nil || got != nil {
			t.Fatalf("ScanNear(%q,%q) = %+v, %v, want rejection without result", job, id, got, err)
		}
	}
	reject("empty", "")
	f := solidTetra(solidPoint{}, 8, false)
	src := scanImport(t, app, "load", solidSTL(f[:3]))
	before := solidJSON(t, src)
	ids := holeIDs(t, src, f[3])
	reject("", src.ID)
	reject("forged", "unknown")
	nearDesktop(t, app, "original", src, nearReport(3, 0))
	if doc, err := app.Preview("ordinary", src.ID, "binary"); err == nil || doc != nil {
		t.Fatalf("expected ordinary open-boundary refusal, got %+v, %v", doc, err)
	}
	holeUnsavable(t, app, src.ID)
	first := holeCandidate(t, app, "fill", src.ID, "binary", ids)
	saved, checkPreview := scanBaseline(t, app, first)
	nearDesktop(t, app, "source", src, nearReport(3, 0))
	checkPreview()
	nearDesktop(t, app, "preview", first, nearReport(0, 0))
	nearCLI(t, cli, string(saved), 0, nearReport(0, 0))
	checkPreview()
	if !bytes.Equal(before, solidJSON(t, src)) {
		t.Fatal("scan changed source view or assessment")
	}

	second := holeCandidate(t, app, "again", src.ID, "binary", ids)
	reject("superseded", first.ID)
	nearDesktop(t, app, "current", second, nearReport(0, 0))
	app.Cancel("again")
	reject("rolled-back", second.ID)
	checkPreview()

	// Replace the source while scanning it. Neither old handle survives.
	var next *Document
	app.progress = func(job, stage string) {
		if job == "in-flight" && next == nil {
			next = scanImport(t, app, "replace", solidSTL(nearLayers(1)))
		}
	}
	reject("in-flight", src.ID)
	if next == nil {
		t.Fatal("replacement did not run")
	}
	reject("stale", src.ID)
	reject("stale-preview", first.ID)
	nearDesktop(t, app, "fresh", next, nearReport(3, 0))
}
