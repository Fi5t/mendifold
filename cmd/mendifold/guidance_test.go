package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepairGuidance(t *testing.T) {
	for _, args := range [][]string{{"inspect", "--guidance", "in"}, {"repair", "--guidance=true", "in"}, {"repair", "--guidance", "--guidance", "in"}} {
		code, out, errText := invoke(args...)
		if code != 2 || out != "" || !strings.Contains(errText, "--guidance") {
			t.Fatalf("usage: %v %d %q %q", args, code, out, errText)
		}
	}
	for _, success := range []bool{false, true} {
		faces := baseTetra()
		if !success {
			faces = faces[:1]
		}
		file := testFile(t, "input.stl", asciiFixture(faces))
		for _, guided := range []bool{false, true} {
			target := filepath.Join(t.TempDir(), "out.stl")
			args := []string{"repair", "--output", target, "--json", file}
			version := 1
			if guided {
				args = append(args, "--guidance")
				version = 4
			}
			code, out, errText := invoke(args...)
			var r map[string]any
			if errText != "" || json.Unmarshal([]byte(out), &r) != nil || r["schema_version"] != float64(version) {
				t.Fatalf("guided %v: exit %d stdout %q stderr %q", guided, code, out, errText)
			}
			refusal, present := r["refusal"]
			_, statErr := os.Stat(target)
			if success {
				if code != 0 || present || r["status"] != "repaired" || statErr != nil {
					t.Fatal(out, statErr)
				}
			} else {
				if code != 3 || present != guided || r["status"] != "unresolved" || !os.IsNotExist(statErr) {
					t.Fatal(out, statErr)
				}
				if guided && refusal.(map[string]any)["cause"] != "open_boundary" {
					t.Fatal(out)
				}
			}
		}
	}
}
