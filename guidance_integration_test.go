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

func guidanceCLI(t *testing.T, cli string, exit int, args ...string) string {
	t.Helper()
	cmd := exec.Command(cli, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit {
		t.Fatalf("%v: %v, want exit %d, stdout %q, stderr %q", args, err, exit, out, stderr.String())
	}
	if exit == 2 || exit == 4 {
		if len(out) != 0 || stderr.Len() == 0 {
			t.Fatalf("operational failure: stdout %q, stderr %q", out, stderr.String())
		}
		return stderr.String()
	}
	if stderr.Len() != 0 || !bytes.HasSuffix(out, []byte("\n")) {
		t.Fatalf("stdout %q, stderr %q", out, stderr.String())
	}
	return string(out)
}

// Check the wire shape. Decoding into a struct could hide omitted record 0,
// a short XYZ tuple, or a null branch where the key must be absent.
func guidanceObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		t.Fatalf("expected JSON object: %v, %s", err, raw)
	}
	return obj
}

func guidanceMerge() string {
	// Skip a flat record before two disjoint shells. Only binary32 makes
	// the x tip of the first coincide with the origin of the second.
	faces := append([]solidFacet{{}}, solidTetra(solidPoint{}, 1, false)...)
	return solidSTL(append(faces, solidTetra(solidPoint{1.0000000001}, 1, false)...))
}

func guidanceContact() []solidFacet {
	// A four-use edge along X. One split moves into the small obstacle
	// inside the positive-Y shell. Records 0 and 1 parent that split.
	o, x := solidPoint{}, solidPoint{16, 0, 0}
	var faces []solidFacet
	for _, y := range []float64{1, -1} {
		p, q := solidPoint{0, y, 1}, solidPoint{0, y, -1}
		faces = append(faces, solidFacet{o, x, p}, solidFacet{x, o, q}, solidFacet{x, p, q}, solidFacet{p, q, o})
	}
	a, b := solidPoint{4, 1.5e-6, -1e-6}, solidPoint{12, 1.5e-6, -1e-6}
	c, d := solidPoint{8, 1.5e-6, 1e-6}, solidPoint{8, 3e-6, 0}
	return append(faces, solidFacet{a, c, b}, solidFacet{a, b, d}, solidFacet{b, c, d}, solidFacet{c, a, d})
}

func TestRepairGuidance(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "mendifold.exe")
	if output, err := exec.Command("go", "build", "-mod=readonly", "-o", cli, "./cmd/mendifold").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	location := func(kind string, record int, points ...solidPoint) map[string]any {
		return map[string]any{"kind": kind, "record": record, "points": points}
	}
	a, b, c := solidPoint{2, 3, 4}, solidPoint{5, 6, 7}, solidPoint{8, 0, 1}
	closed := solidTetra(solidPoint{-10, -10, -10}, 1, false)
	isolated := append(closed, solidFacet{}, solidFacet{a, b, c})
	contact := guidanceContact()
	for _, tc := range []struct {
		name, input, format           string
		operation, cause, why, action string
		locations                     []any
		details                       []string
		after                         int
		edgeValid                     bool
	}{
		{"boundary", solidSTL([]solidFacet{{}, {a, b, c}, {c, b, a}}), "",
			"orient", "open_boundary", "open boundary", "close",
			[]any{location("edge", 1, a, b)}, []string{"source face 1 ", "[2 3 4]", "[5 6 7]"}, 1, false},
		{"isolated", solidSTL(isolated), "",
			"orient", "open_boundary", "open boundary", "close",
			[]any{location("edge", 5, a, b)}, []string{"source face 5 ", "[2 3 4]", "[5 6 7]"}, 5, false},
		{"merge", guidanceMerge(), "binary",
			"convert", "vertex_merge", "merged distinct vertices", "original",
			[]any{location("point", 2, solidPoint{1}), location("point", 5, solidPoint{1.0000000001})},
			[]string{"[1 0 0]", "[1.0000000001 0 0]", "source face 2 ", "source face 5 ", "binary", "precision"}, 8, true},
		{"contact", solidSTL(contact), "",
			"verify", "forbidden_contact", "contact", "separate",
			[]any{location("region", 0, contact[0][:]...), location("region", 1, contact[1][:]...), location("face", 11, contact[11][:]...)},
			[]string{"approximate", "source face 0 ", "source face 1 ", "source face 11 ",
				fmt.Sprint(contact[0]), fmt.Sprint(contact[1]), fmt.Sprint(contact[11])}, 16, true},
		{"flat", solidSTL([]solidFacet{{}}), "",
			"cleanup", "no_surface", "no positive-area facets remain", "restore",
			[]any{}, []string{"no surviving surface", "location"}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path, dest := filepath.Join(dir, "input.stl"), filepath.Join(dir, "out.stl")
			if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			app := NewApp()
			src := scanImport(t, app, "load", tc.input)
			if tc.name == "contact" {
				checkDesktopScan(t, app, "before", src.ID, 0, 0, [][2]int{}, [][2]int{})
			}
			args := []string{"repair", "--output", dest, path}
			if tc.format != "" {
				args = append(args, "--format", tc.format)
			}
			run := func(flags ...string) string {
				t.Helper()
				out := guidanceCLI(t, cli, 3, append(args, flags...)...)
				entries, err := os.ReadDir(dir)
				if err != nil || len(entries) != 1 || entries[0].Name() != "input.stl" {
					t.Fatalf("unexpected files after refusal: %v, %v", entries, err)
				}
				if data, err := os.ReadFile(path); err != nil || string(data) != tc.input {
					t.Fatalf("source altered: %v", err)
				}
				return out
			}
			guided := guidanceObject(t, []byte(run("--guidance", "--json")))
			refusal, ok := guided["refusal"].(map[string]any)
			if !ok {
				t.Fatalf("missing refusal in %v", guided)
			}
			why, _ := refusal["explanation"].(string)
			action, _ := refusal["action"].(string)
			if !strings.Contains(strings.ToLower(why), tc.why) || !strings.Contains(strings.ToLower(action), tc.action) {
				t.Errorf("explanation %q, action %q", why, action)
			}
			checkSolidJSON(t, "refusal", refusal, map[string]any{
				"operation": tc.operation, "cause": tc.cause, "explanation": why, "action": action, "locations": tc.locations,
			})
			reason, _ := guided["reason"].(string)
			for _, detail := range append(tc.details, why, action) {
				if !strings.Contains(strings.ToLower(reason), strings.ToLower(detail)) {
					t.Errorf("reason missing %q: %s", detail, reason)
				}
			}
			ordinary := guidanceObject(t, []byte(run("--json")))
			after, ok := ordinary["after"].(map[string]any)
			if !ok || after["triangles"] != float64(tc.after) || after["edge_valid"] != tc.edgeValid {
				t.Errorf("v1 after = %v, want %d triangles, edge_valid %t", ordinary["after"], tc.after, tc.edgeValid)
			}
			want := map[string]any{"schema_version": 1, "status": "unresolved", "input_format": "ascii",
				"before": guidanceObject(t, solidJSON(t, src.Mesh.Assessment)), "after": after, "output": nil, "reason": reason}
			checkSolidJSON(t, "v1", ordinary, want)
			want["schema_version"], want["refusal"] = 4, refusal
			checkSolidJSON(t, "v4", guided, want)
			if plain := run(); !strings.HasPrefix(plain, "unresolved (ascii input)") || !strings.Contains(plain, reason) || run("--guidance") != plain {
				t.Errorf("text report: %q", plain)
			}
			result, err := app.PreviewGuided("guided", src.ID, tc.format)
			if err != nil || src.ID == "" {
				t.Fatalf("preview source %q: %v", src.ID, err)
			}
			checkSolidJSON(t, "bridge", guidanceObject(t, solidJSON(t, result)), map[string]any{"source": src.ID, "refusal": refusal})
			if doc, err := app.Preview("legacy", src.ID, tc.format); doc != nil || err == nil || err.Error() != reason {
				t.Errorf("legacy preview: %v, %v", doc, err)
			}
			if scan, err := app.Scan("inspect", src.ID); err != nil || scan == nil || scan.Document != src.ID {
				t.Errorf("inspection after refusal: %v, %v", scan, err)
			}
			if saved, err := app.Save(src.ID); err == nil || saved.Path != "" {
				t.Errorf("saved refused source: %+v, %v", saved, err)
			}
		})
	}
	t.Run("retry", func(t *testing.T) {
		input := guidanceMerge()
		dir := t.TempDir()
		path := filepath.Join(dir, "input.stl")
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		app := NewApp()
		src := scanImport(t, app, "load", input)
		before := guidanceCandidate(t, app, "prior", src.ID)
		if got, err := app.PreviewGuided("lossy", src.ID, "binary"); err != nil || got == nil || got.Refusal == nil || got.Candidate != nil {
			t.Fatalf("binary preview: %+v, %v", got, err)
		}
		// A refusal on the same source must invalidate even the old handle.
		stale := filepath.Join(dir, "stale.stl")
		app.chooseOutput = func(string) (string, error) {
			t.Error("opened Save dialog for a stale preview")
			return stale, nil
		}
		if saved, err := app.Save(before.ID); err == nil || saved.Path != "" {
			t.Errorf("saved prior candidate: %+v, %v", saved, err)
		}
		if _, err := os.Lstat(stale); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected stale output: %v", err)
		}
		doc := guidanceCandidate(t, app, "retry", src.ID)
		if doc.ID == before.ID {
			t.Error("retry reused the old candidate ID")
		}
		app.chooseOutput = func(string) (string, error) { return path, nil }
		if saved, err := app.Save(doc.ID); err == nil || saved.Path != "" || !strings.Contains(err.Error(), path) {
			t.Errorf("save to existing path: %+v, %v", saved, err)
		}
		saved := scanSave(t, app, doc.ID)
		for _, mode := range []struct {
			flags   []string
			version int
		}{
			{[]string{"repair"}, 0},
			{[]string{"repair", "--guidance"}, 0},
			{[]string{"repair", "--json"}, 1},
			{[]string{"repair", "--guidance", "--json"}, 4},
		} {
			dest := filepath.Join(t.TempDir(), "retry.stl")
			out := guidanceCLI(t, cli, 0, append(mode.flags, "--output", dest, path)...)
			if mode.version != 0 {
				checkSolidJSON(t, "success", guidanceObject(t, []byte(out)), map[string]any{
					"schema_version": mode.version, "status": "repaired", "input_format": "ascii", "output": dest, "reason": nil,
					"before": guidanceObject(t, solidJSON(t, src.Mesh.Assessment)), "after": guidanceObject(t, solidJSON(t, doc.Mesh.Assessment)),
				})
			} else if !strings.HasPrefix(out, "repaired (ascii input)") || !strings.Contains(out, dest) {
				t.Errorf("success text: %q", out)
			}
			if data, err := os.ReadFile(dest); err != nil || !bytes.Equal(data, saved) {
				t.Errorf("published bytes differ for %v: %v", mode.flags, err)
			}
		}
		for _, args := range [][]string{
			{"inspect", "--guidance", path},
			{"repair", "--guidance=true", "--output", stale, path},
			{"repair", "--guidance", "--output", stale, path, "--guidance"},
		} {
			if msg := guidanceCLI(t, cli, 2, args...); !strings.Contains(msg, "--guidance") {
				t.Errorf("usage diagnostic: %q", msg)
			}
		}
		// Destination errors take precedence even for a lossy conversion.
		msg := guidanceCLI(t, cli, 4, "repair", "--guidance", "--json", "--format", "binary", "--output", path, path)
		if !strings.Contains(msg, path) || !strings.Contains(msg, "new") || strings.Contains(msg, "vertex_merge") {
			t.Errorf("destination diagnostic: %q", msg)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != input {
			t.Fatalf("source altered: %v", err)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
			t.Errorf("unexpected files after errors: %v, %v", files, err)
		}
	})
}

func guidanceCandidate(t *testing.T, app *App, job, source string) *Document {
	t.Helper()
	got, err := app.PreviewGuided(job, source, "")
	if err != nil || got == nil || got.Candidate == nil {
		t.Fatalf("preview %q: %+v, %v", job, got, err)
	}
	doc := got.Candidate
	if doc.ID == "" || doc.ID == source || !doc.Mesh.Assessment.EdgeValid || doc.Mesh.Binary {
		t.Fatalf("invalid ASCII candidate: %+v", doc)
	}
	checkSolidJSON(t, "success branch", guidanceObject(t, solidJSON(t, got)),
		map[string]any{"source": source, "candidate": map[string]any{
			"id": doc.ID, "name": "input-repaired.stl", "mesh": guidanceObject(t, solidJSON(t, doc.Mesh)),
		}})
	return doc
}

func TestRepairGuidanceJobs(t *testing.T) {
	app := NewApp()
	src := scanImport(t, app, "load", guidanceMerge())
	if got, err := app.PreviewGuided("bad", src.ID, "other"); got != nil || err == nil || !strings.Contains(err.Error(), "format") {
		t.Fatalf("invalid format: %+v, %v", got, err)
	}
	prior := guidanceCandidate(t, app, "prior", src.ID)
	saved := scanSave(t, app, prior.ID)
	// Cancel can arrive after the refusal was committed but before delivery.
	if late, err := app.PreviewGuided("late", src.ID, "binary"); err != nil || late == nil || late.Refusal == nil {
		t.Fatalf("expected a refusal before late cancellation: %+v, %v", late, err)
	}
	app.Cancel("late")
	if !bytes.Equal(saved, scanSave(t, app, prior.ID)) {
		t.Fatal("late cancellation failed to restore the prior candidate")
	}
	// Interrupt a would-be refusal after it acquires its source snapshot.
	var next, candidate *Document
	app.progress = func(job, _ string) {
		switch job {
		case "cancel":
			app.Cancel(job)
		case "replace":
			next = scanImport(t, app, "new", solidSTL(solidTetra(solidPoint{10}, 2, false)))
			candidate = guidanceCandidate(t, app, "new-preview", next.ID)
		}
	}
	for _, job := range []string{"cancel", "replace"} {
		if got, err := app.PreviewGuided(job, src.ID, "binary"); got != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("%s returned %+v, %v", job, got, err)
		}
		if job == "cancel" && !bytes.Equal(saved, scanSave(t, app, prior.ID)) {
			t.Fatal("cancellation changed the retained candidate")
		}
	}
	app.Cancel("replace")
	app.Cancel("late")
	if next == nil || next.ID == src.ID || candidate == nil {
		t.Fatal("replacement did not acquire fresh documents")
	}
	if got, err := app.PreviewGuided("stale", src.ID, "binary"); got != nil || err == nil {
		t.Errorf("stale source returned %+v, %v", got, err)
	}
	if bytes.Equal(saved, scanSave(t, app, candidate.ID)) {
		t.Fatal("stale job restored the old candidate")
	}
	guidanceCandidate(t, app, "retry", next.ID)
}
