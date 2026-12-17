package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type solidPoint [3]float64
type solidFacet [3]solidPoint

func solidTetra(origin solidPoint, size float64, inverted bool) []solidFacet {
	x, y, z := origin, origin, origin
	x[0] += size
	y[1] += size
	z[2] += size
	// The first three normals point down the negative axes, the last toward (1,1,1).
	faces := []solidFacet{{origin, z, y}, {origin, x, z}, {origin, y, x}, {x, y, z}}
	if inverted {
		for i := range faces {
			faces[i][1], faces[i][2] = faces[i][2], faces[i][1]
		}
	}
	return faces
}

func solidSTL(faces []solidFacet) string {
	var b strings.Builder
	b.WriteString("solid\n")
	for _, face := range faces {
		b.WriteString("facet normal 0 0 0 outer loop")
		for _, p := range face {
			fmt.Fprintf(&b, " vertex %g %g %g", p[0], p[1], p[2])
		}
		b.WriteString(" endloop endfacet\n")
	}
	b.WriteString("endsolid\n")
	return b.String()
}

func solidInspect(t *testing.T, cli, path string, exit int, flags ...string) map[string]any {
	t.Helper()
	args := append([]string{"inspect", "--json", path}, flags...)
	cmd := exec.Command(cli, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit {
		t.Fatalf("%v: %v, want exit %d, stderr %q, stdout %s", args, err, exit, stderr.String(), raw)
	}
	var report map[string]any
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("%v: %v, stdout %s", args, err, raw)
	}
	return report
}

type shellWant struct {
	status  string
	records []int
}

type solidCase struct {
	name          string
	input         string
	binary        bool
	exit, winding int
	shells        []shellWant
	hits          map[[2]int][2]int // record pair to drawable pair, independent of encounter order
}

func solidCases() []solidCase {
	outer := solidTetra(solidPoint{}, 8, false)
	inverted := solidTetra(solidPoint{}, 8, true)
	other := solidTetra(solidPoint{10, 0, 0}, 8, true)
	inner := solidTetra(solidPoint{1, 1, 1}, 1, true)
	moved := solidTetra(solidPoint{5, 5, 5}, 1, true) // outside, still inside outer's bounding box
	flat := solidFacet{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}}
	out := shellWant{"outward", []int{0, 1, 2, 3}}
	in := shellWant{"likely_inverted", []int{0, 1, 2, 3}}
	unclear := shellWant{"indeterminate", []int{0, 1, 2, 3}}
	both := []shellWant{unclear, {"indeterminate", []int{4, 5, 6, 7}}}
	open := shellWant{"indeterminate", []int{4, 5, 6}}
	var mixed []solidFacet
	for i := range outer {
		mixed = append(mixed, other[i], outer[i])
	}

	// A closed bipyramid over a bow tie. Base edges 0 and 2 cross, so
	// both faces on one edge meet both faces on the other.
	base := []solidPoint{{-1, -1, 0}, {1, 1, 0}, {-1, 1, 0}, {1, -1, 0}}
	var bow []solidFacet
	for i, p := range base {
		bow = append(bow, solidFacet{p, base[(i+1)%4], {0, 0, 2}})
	}
	for i, p := range base {
		bow = append(bow, solidFacet{base[(i+1)%4], p, {0, 0, -2}})
	}

	return []solidCase{
		{name: "SO1-outward", input: solidSTL(outer), shells: []shellWant{out}},
		{name: "SO1-inverted", input: solidSTL(inverted), shells: []shellWant{in}},
		{name: "SO2-interleaved", input: solidSTL(mixed), shells: []shellWant{
			{"likely_inverted", []int{0, 2, 4, 6}}, {"outward", []int{1, 3, 5, 7}},
		}},
		{name: "SO3-nested", input: solidSTL(append(outer, inner...)), shells: both},
		{name: "SO3-separated", input: solidSTL(append(outer, moved...)), shells: []shellWant{out, {"likely_inverted", []int{4, 5, 6, 7}}}},
		{name: "SO3-open-inside", input: solidSTL(append(outer, inner[:3]...)), exit: 1, shells: []shellWant{unclear, open}},
		{name: "SO3-open-outside", input: solidSTL(append(outer, moved[:3]...)), exit: 1, shells: []shellWant{out, open}},
		{name: "SO4-open", input: solidSTL(outer[:3]), exit: 1, shells: []shellWant{{"indeterminate", []int{0, 1, 2}}}},
		{name: "SO4-local-winding", input: tetra, exit: 1, winding: 3, shells: []shellWant{unclear}},
		{name: "SO4-duplicate", input: solidSTL(append(outer, inverted[0])), exit: 1, shells: []shellWant{{"indeterminate", []int{0, 1, 2, 3, 4}}}},
		{name: "SO4-flat-prefix", input: solidSTL(append([]solidFacet{flat}, inverted...)), exit: 1, shells: []shellWant{{"likely_inverted", []int{1, 2, 3, 4}}}},
		{name: "SO4-all-flat", input: solidSTL([]solidFacet{flat, {}}), exit: 1},
		{name: "SO4-touch", input: solidSTL(append(outer, solidTetra(solidPoint{8, 0, 0}, 1, true)...)), shells: both},
		{name: "SO4-self-crossing", input: solidSTL(bow), shells: []shellWant{{"indeterminate", []int{0, 1, 2, 3, 4, 5, 6, 7}}},
			hits: map[[2]int][2]int{{0, 2}: {0, 2}, {0, 6}: {0, 6}, {2, 4}: {2, 4}, {4, 6}: {4, 6}}},
		// Only the outer sloping face cuts the three axis-aligned faces.
		{name: "SO4-crossing", input: solidSTL(append(outer, solidTetra(solidPoint{1, 1, 1}, 8, true)...)), shells: both,
			hits: map[[2]int][2]int{{3, 4}: {3, 4}, {3, 5}: {3, 5}, {3, 6}: {3, 6}}},
		{name: "SO4-crossing-skipped-records", input: scanShells, exit: 1, shells: []shellWant{
			{"indeterminate", []int{1, 2, 8, 9, 10}}, {"indeterminate", []int{3, 5, 6, 7}},
		}, hits: map[[2]int][2]int{{1, 3}: {0, 2}, {1, 5}: {0, 3}, {1, 6}: {0, 4}}},
		{name: "SO5-translated-small", input: solidSTL(solidTetra(solidPoint{1 << 30, -1 << 30, 1 << 30}, 0x1p-6, true)), shells: []shellWant{in}},
		{name: "SO5-translated-large", input: solidSTL(solidTetra(solidPoint{-1 << 30, 1 << 30, 1 << 30}, 1<<16, true)), shells: []shellWant{in}},
	}
}

func TestShellOrientation(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "mendifold.exe")
	if output, err := exec.Command("go", "build", "-mod=readonly", "-o", cli, "./cmd/mendifold").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	for _, tc := range solidCases() {
		t.Run(tc.name, func(t *testing.T) {
			a := NewApp()
			source := scanImport(t, a, "load", tc.input)
			checkSolidDocument(t, cli, a, source, tc)
		})
	}
	t.Run("snapshots", func(t *testing.T) {
		a := NewApp()
		// Repair may drop a duplicate but must preserve global winding.
		faces := solidTetra(solidPoint{}, 8, true)
		input := solidSTL(append(faces, faces[0]))
		source := scanImport(t, a, "load", input)
		candidate := scanPreview(t, a, "preview", source.ID)
		saved, checkPreview := scanBaseline(t, a, candidate)
		t.Run("source", func(t *testing.T) {
			checkSolidDocument(t, cli, a, source, solidCase{input: input, exit: 1,
				shells: []shellWant{{"indeterminate", []int{0, 1, 2, 3, 4}}}})
		})
		checkPreview()
		t.Run("candidate", func(t *testing.T) {
			checkSolidDocument(t, cli, a, candidate, solidCase{input: string(saved), binary: true,
				shells: []shellWant{{"likely_inverted", []int{0, 1, 2, 3}}}})
		})
		checkPreview()
	})
}

type solidScanner interface {
	ScanSolids(job, document string) (*ScanResult, error)
}

func requireSolidScanner(t *testing.T, a *App) solidScanner {
	t.Helper()
	scanner, ok := any(a).(solidScanner)
	if !ok {
		t.Fatal("App is missing ScanSolids(job, document string) (*ScanResult, error)")
	}
	return scanner
}

func solidJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func checkSolidJSON(t *testing.T, label string, got, want any) {
	t.Helper()
	actual, expected := solidJSON(t, got), solidJSON(t, want)
	if !bytes.Equal(actual, expected) {
		t.Errorf("%s = %s, want %s", label, actual, expected)
	}
}

func solidBridge(t *testing.T, scan func(string, string) (*ScanResult, error), job, id string) map[string]any {
	t.Helper()
	got, err := scan(job, id)
	if err != nil || got == nil {
		t.Fatalf("scan(%q, %q) = %+v, %v", job, id, got, err)
	}
	var fields map[string]any
	if err := json.Unmarshal(solidJSON(t, got), &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func checkShells(t *testing.T, label string, result map[string]any, want []shellWant) {
	t.Helper()
	shells, ok := result["shells"].([]any)
	if !ok || len(shells) != len(want) {
		t.Errorf("%s: want array of %d shells, got %s", label, len(want), solidJSON(t, result))
		return
	}
	for i, expected := range want {
		shell, _ := shells[i].(map[string]any)
		reason, _ := shell["reason"].(string)
		if strings.TrimSpace(reason) == "" {
			t.Errorf("%s shells[%d] missing explanation: %v", label, i, shells[i])
		}
		checkSolidJSON(t, fmt.Sprintf("%s shells[%d]", label, i), shell, map[string]any{
			"status": expected.status, "records": expected.records, "reason": reason,
		})
	}
}

func checkSolidDocument(t *testing.T, cli string, a *App, doc *Document, tc solidCase) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.stl")
	if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
		t.Fatal(err)
	}
	plain := solidInspect(t, cli, path, tc.exit)
	deep := solidInspect(t, cli, path, tc.exit, "--deep")
	legacy := solidBridge(t, a.Scan, "plain-"+doc.ID, doc.ID)
	t.Run("controls", func(t *testing.T) {
		affected := make(map[int]bool)
		for pair := range tc.hits {
			affected[pair[0]], affected[pair[1]] = true, true
		}
		scanParity(t, cli, a, doc, []byte(tc.input), tc.exit, len(affected), tc.hits)
		status, format := "edge_valid", "ascii"
		if tc.exit == 1 {
			status = "edge_invalid"
		}
		if tc.binary {
			format = "binary"
		}
		before, ok := plain["before"].(map[string]any)
		if !ok || before["edge_valid"] != (tc.exit == 0) || before["inconsistent_winding_edges"] != float64(tc.winding) {
			t.Errorf("unexpected edge assessment %v, want %s with %d winding conflicts", before, status, tc.winding)
		}
		want := map[string]any{
			"schema_version": 1, "status": status, "input_format": format,
			"before": before, "after": nil, "output": nil, "reason": nil,
		}
		checkSolidJSON(t, "inspect v1", plain, want)
		want["schema_version"] = 2
		want["intersections"] = map[string]any{"pairs": len(tc.hits), "faces": len(affected), "examples": legacy["examples"]}
		checkSolidJSON(t, "inspect --deep v2", deep, want)
	})
	t.Run("solids", func(t *testing.T) {
		var report, bridge map[string]any
		t.Run("cli", func(t *testing.T) {
			report = solidInspect(t, cli, path, tc.exit, "--independent-solids")
			checkShells(t, "inspect", report, tc.shells)
			deep["schema_version"], deep["shells"] = 3, report["shells"]
			checkSolidJSON(t, "implicit deep v3", report, deep)
			checkSolidJSON(t, "explicit deep v3", solidInspect(t, cli, path, tc.exit, "--deep", "--independent-solids"), deep)
			if data, err := os.ReadFile(path); err != nil || string(data) != tc.input {
				t.Fatalf("inspect changed input: %v", err)
			}
		})
		t.Run("desktop", func(t *testing.T) {
			scanner := requireSolidScanner(t, a)
			bridge = solidBridge(t, scanner.ScanSolids, "solids-"+doc.ID, doc.ID)
			checkShells(t, "ScanSolids", bridge, tc.shells)
			legacy["shells"] = bridge["shells"]
			checkSolidJSON(t, "ScanSolids", bridge, legacy)
		})
		if report != nil && bridge != nil {
			checkSolidJSON(t, "desktop vs CLI shells", bridge["shells"], report["shells"])
		}
	})
}

func TestShellOrientationJobs(t *testing.T) {
	a := NewApp()
	scanner := requireSolidScanner(t, a)
	reject := func(job, id string) {
		t.Helper()
		if got, err := scanner.ScanSolids(job, id); err == nil || got != nil {
			t.Fatalf("ScanSolids(%q, %q) = %+v, %v, want rejection without a result", job, id, got, err)
		}
	}
	source := scanImport(t, a, "load", tetra)
	first := scanPreview(t, a, "first", source.ID)
	second := scanPreview(t, a, "second", source.ID)
	_, checkPreview := scanBaseline(t, a, second)
	reject("", source.ID)
	reject("empty", "")
	reject("missing", "unknown")
	reject("stale", first.ID)

	a.progress = func(job, stage string) {
		if job == "cancel" && stage != "" {
			a.Cancel(job)
		}
	}
	if got, err := scanner.ScanSolids("cancel", second.ID); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled ScanSolids = %+v, %v", got, err)
	}
	checkPreview()
	retry := solidBridge(t, scanner.ScanSolids, "retry", second.ID)
	if shells, ok := retry["shells"].([]any); !ok || len(shells) != 1 || retry["document"] != second.ID {
		t.Errorf("retry did not return the current candidate's shell: %v", retry)
	}
	checkPreview()
	// Neither cancellation nor success should consume the preview rollback point.
	a.Cancel("second")
	reject("rolled-back", second.ID)
	scanSave(t, a, first.ID)

	var replacement *Document
	a.progress = func(job, stage string) {
		if job == "in-flight" && replacement == nil {
			replacement = scanImport(t, a, "replace", scanShells)
		}
	}
	reject("in-flight", source.ID)
	if replacement == nil {
		t.Fatal("source was not replaced during the scan")
	}
	reject("old-source", source.ID)
	reject("old-candidate", first.ID)
}
