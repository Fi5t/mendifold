package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInspectIndependentSolids(t *testing.T) {
	faces := baseTetra()
	for i := range faces {
		faces[i][1], faces[i][2] = faces[i][2], faces[i][1]
	}
	input := testFile(t, "inward.stl", asciiFixture(faces))
	for _, flags := range [][]string{{}, {"--deep"}} {
		args := append([]string{"inspect", "--json", input}, flags...)
		code, out, errText := invoke(args...)
		if code != 0 || errText != "" || strings.Contains(out, "shells") {
			t.Fatalf("unexpected implicit verdict: %d %q %q", code, out, errText)
		}
		code, out, errText = invoke(append(args, "--independent-solids")...)
		var result struct {
			Version       int `json:"schema_version"`
			Status        string
			Intersections *struct{ Pairs int }
			Shells        []struct {
				Status, Reason string
				Records        []int
			}
		}
		if code != 0 || errText != "" || json.Unmarshal([]byte(out), &result) != nil ||
			result.Version != 3 || result.Status != "edge_valid" || result.Intersections == nil ||
			result.Intersections.Pairs != 0 || len(result.Shells) != 1 ||
			result.Shells[0].Status != "likely_inverted" || result.Shells[0].Reason == "" ||
			len(result.Shells[0].Records) != 4 {
			t.Fatalf("expected inverted shell: %d %q %q", code, out, errText)
		}
	}
	if code, out, errText := invoke("inspect", "--independent-solids", input); code != 0 ||
		!strings.Contains(out, "Shell 1") || !strings.Contains(out, "likely inverted") || errText != "" {
		t.Fatalf("missing orientation in text: %d %q %q", code, out, errText)
	}
	flat := testFile(t, "flat.stl", binaryFixture([]testFace{{}}))
	if code, out, _ := invoke("inspect", "--independent-solids", "--json", flat); code != 1 || !strings.Contains(out, `"shells":[]`) {
		t.Fatalf("no shells: %d %q", code, out)
	}
}

func TestIndependentSolidsUsage(t *testing.T) {
	for _, args := range [][]string{
		{"inspect", "--independent-solids", "--independent-solids", "file"},
		{"inspect", "--independent-solids=yes", "file"},
		{"repair", "--independent-solids", "--output", "out", "file"},
	} {
		if code, out, errText := invoke(args...); code != 2 || out != "" || !strings.Contains(errText, "--independent-solids") {
			t.Fatalf("%v: %d %q %q", args, code, out, errText)
		}
	}
}
