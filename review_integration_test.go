package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Fi5t/mendifold/internal/mesh"
)

func TestReviewGeometry(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "mendifold.exe")
	if output, err := exec.Command("go", "build", "-mod=readonly", "-o", cli, "./cmd/mendifold").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	t.Run("volume", func(t *testing.T) { reviewVolume(t, cli) })
	t.Run("enclosure", func(t *testing.T) { reviewEnclosure(t, cli) })
}

func reviewVolume(t *testing.T, cli string) {
	// Six times the total volume is 2^-43 plus the near tetrahedron's
	// X leg. Rounding the near tip to binary32 loses 4.63257% overall.
	tetra := func(x0, dx, dy, dz float64) []solidFacet {
		o, x := solidPoint{x0}, solidPoint{x0 + dx}
		y, z := solidPoint{x0, dy}, solidPoint{x0, 0, dz}
		return []solidFacet{{o, y, x}, {o, x, z}, {y, o, z}, {x, y, z}}
	}
	far := tetra(1<<40, 1<<17, 0x1p-30, 0x1p-30)
	near := tetra(1, 1e-6, 1, 1)
	for _, order := range []struct {
		name  string
		input string
	}{
		{"far-first", solidSTL(append(far, near...))},
		{"near-first", solidSTL(append(near, far...))},
	} {
		t.Run(order.name, func(t *testing.T) {
			for _, mode := range []struct {
				name    string
				version float64
				binary  bool
			}{
				{"v1-binary", 1, true}, {"v4-binary", 4, true},
				{"v1-original", 1, false}, {"v4-original", 4, false},
			} {
				t.Run(mode.name, func(t *testing.T) {
					dir := t.TempDir()
					src, dest := filepath.Join(dir, "input.stl"), filepath.Join(dir, "out.stl")
					if err := os.WriteFile(src, []byte(order.input), 0600); err != nil {
						t.Fatal(err)
					}
					args := []string{"repair", "--json", "--output", dest, src}
					if mode.version == 4 {
						args = append(args, "--guidance")
					}
					exit := 0
					if mode.binary {
						args = append(args, "--format", "binary")
						exit = 3
					}
					// Check publication even when the process returns the wrong status.
					cmd := exec.Command(cli, args...)
					raw, err := cmd.Output()
					if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit {
						t.Errorf("repair returned %v (%v), want exit %d", cmd.ProcessState, err, exit)
					}
					if data, err := os.ReadFile(src); err != nil || string(data) != order.input {
						t.Errorf("source changed: %v", err)
					}
					report := guidanceObject(t, raw)
					if report["schema_version"] != mode.version || report["input_format"] != "ascii" {
						t.Errorf("wrong repair report: %s", raw)
					}
					if !mode.binary {
						if report["status"] != "repaired" || report["output"] != dest {
							t.Errorf("original format repair: %s", raw)
						}
						if data, err := os.ReadFile(dest); err != nil || !bytes.HasPrefix(data, []byte("solid")) {
							t.Errorf("missing ASCII output: %v", err)
						}
						return
					}
					reviewNoOutput(t, dest)
					reason, _ := report["reason"].(string)
					if report["status"] != "unresolved" || report["output"] != nil || !strings.Contains(strings.ToLower(reason), "volume") {
						t.Errorf("want volume refusal, got status %v, output %v, reason %q", report["status"], report["output"], reason)
					}
					if mode.version == 4 {
						r, _ := report["refusal"].(map[string]any)
						if r["operation"] != "convert" || r["cause"] != "measure_drift" {
							t.Errorf("want convert/measure_drift, got %v", r)
						}
					}
				})
			}
			t.Run("desktop-binary", func(t *testing.T) {
				app := NewApp()
				src := scanImport(t, app, "load", order.input)
				got, err := app.PreviewGuided("binary", src.ID, "binary")
				if err != nil || got == nil || got.Source != src.ID {
					t.Fatalf("PreviewGuided: %+v, %v", got, err)
				}
				if r := got.Refusal; r == nil || r.Operation != "convert" || r.Cause != "measure_drift" {
					t.Errorf("want convert/measure_drift, got %v", r)
				}
				id := src.ID
				if got.Candidate != nil {
					id = got.Candidate.ID
					t.Errorf("binary preview exposed candidate %q", id)
				}
				dest := filepath.Join(t.TempDir(), "out.stl")
				app.chooseOutput = func(string) (string, error) { return dest, nil }
				if saved, err := app.Save(id); err == nil || saved.Path != "" {
					t.Errorf("Save after refusal: %+v, %v", saved, err)
				}
				reviewNoOutput(t, dest)
			})
			t.Run("desktop-original", func(t *testing.T) {
				app := NewApp()
				src := scanImport(t, app, "load", order.input)
				doc := guidanceCandidate(t, app, "original", src.ID)
				if !bytes.HasPrefix(scanSave(t, app, doc.ID), []byte("solid")) {
					t.Error("expected saved ASCII STL")
				}
			})
		})
	}
}

func reviewNoOutput(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no output at %s, Lstat error = %v", path, err)
	}
}

func reviewEnclosure(t *testing.T, cli string) {
	o, x, y, z := solidPoint{}, solidPoint{12}, solidPoint{0, 12}, solidPoint{0, 0, 12}
	sides := []solidFacet{{o, x, z}, {o, z, y}, {x, y, z}}
	// Only the base is subdivided. Its three edges meet unsplit side faces.
	a, b, c := solidPoint{0, 6}, solidPoint{6, 6}, solidPoint{6}
	whole := append(sides, solidFacet{o, y, x})
	split := append(sides, solidFacet{o, a, c}, solidFacet{a, y, b}, solidFacet{c, b, x}, solidFacet{a, b, c})
	for _, sign := range []struct {
		name, definite string
		reversed       bool
	}{
		{"reversed", "likely_inverted", true}, {"positive", "outward", false},
	} {
		for _, tc := range []struct {
			name  string
			outer []solidFacet
			x     float64
			exit  int
			pairs uint64
			want  string
		}{
			{"split", split, 2, 1, 9, "indeterminate"},
			{"whole", whole, 2, 0, 0, "indeterminate"},
			{"separate", split, 18, 1, 9, sign.definite},
		} {
			t.Run(tc.name+"-"+sign.name, func(t *testing.T) {
				inner := solidTetra(solidPoint{tc.x, 2, 2}, 1, sign.reversed)
				input := solidSTL(append(tc.outer, inner...))
				first := len(tc.outer)
				records := []int{first, first + 1, first + 2, first + 3}
				check := func(t *testing.T, pairs uint64, shells []mesh.ShellOrientation) {
					t.Helper()
					if pairs != tc.pairs {
						t.Errorf("got %d conflict pairs, want %d", pairs, tc.pairs)
					}
					for _, shell := range shells {
						ids := slices.Clone(shell.Records)
						slices.Sort(ids)
						if slices.Equal(ids, records) {
							if shell.Status != tc.want || strings.TrimSpace(shell.Reason) == "" {
								t.Errorf("records %v: got %q (%s), want %q with explanation", ids, shell.Status, shell.Reason, tc.want)
							}
							return
						}
					}
					t.Errorf("missing shell for records %v in %+v", records, shells)
				}
				t.Run("cli", func(t *testing.T) {
					path := filepath.Join(t.TempDir(), "input.stl")
					if err := os.WriteFile(path, []byte(input), 0600); err != nil {
						t.Fatal(err)
					}
					raw := guidanceCLI(t, cli, tc.exit, "inspect", "--independent-solids", "--json", path)
					var report struct {
						Version       int `json:"schema_version"`
						Before        mesh.Assessment
						Intersections mesh.Intersections
						Shells        []mesh.ShellOrientation
					}
					if err := json.Unmarshal([]byte(raw), &report); err != nil {
						t.Fatal(err)
					}
					if report.Version != 3 || report.Before.Triangles != first+4 || report.Before.EdgeValid != (tc.exit == 0) {
						t.Errorf("unexpected inspection: %s", raw)
					}
					check(t, report.Intersections.Pairs, report.Shells)
				})
				t.Run("desktop", func(t *testing.T) {
					app := NewApp()
					src := scanImport(t, app, "load", input)
					got, err := app.ScanSolids("solids", src.ID)
					if err != nil || got == nil || got.Document != src.ID || src.Mesh.Assessment.Triangles != first+4 {
						t.Fatalf("ScanSolids: %+v, %v", got, err)
					}
					check(t, got.Pairs, got.Shells)
				})
			})
		}
	}
}
