package mesh

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const brokenSHA256 = "e4e124b78e04949180d8b99182ee892c72197bb45d9afb148b233710507eeb85"
const referenceSHA256 = "72715330ced5c33fed039f51aafd273f3efb9ea5c09ad06f1190ab80edaeda65"

func TestFixtureRepair(t *testing.T) {
	if os.Getenv("MENDIFOLD_RUN_FIXTURES") != "1" {
		t.Skip("set MENDIFOLD_RUN_FIXTURES=1 to run the independent geometry checks")
	}
	for _, f := range []struct{ path, hash string }{
		{"testdata/broken.stl", brokenSHA256}, {"testdata/fixed.stl", referenceSHA256},
	} {
		raw, err := os.ReadFile(f.path)
		if err != nil {
			t.Fatalf("restore the local fixture %s: %v", f.path, err)
		}
		if sum := fmt.Sprintf("%x", sha256.Sum256(raw)); sum != f.hash {
			t.Fatalf("restore the original %s; SHA-256 is %s, expected %s", f.path, sum, f.hash)
		}
	}
	dir := os.Getenv("MENDIFOLD_FIXTURE_ARTIFACTS")
	if dir == "" {
		dir = t.TempDir()
	}
	input, format, err := parseSTL(t.Context(), fileBytes(t, "testdata/broken.stl"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "fixture-candidate.stl")
	c, result, ioErr := NewPublisher().repairFile(input, out, format)
	after := result.After
	if result.Unresolved != nil || result.Warning != "" || ioErr != nil {
		t.Fatalf("fixture repair: %+v, %v", result, ioErr)
	}
	ledgerPath := filepath.Join(dir, "fixture-edits.json")
	ledger, err := json.MarshalIndent(c.ledger, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(ledgerPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(append(ledger, '\n'))
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("write ledger: %v %v", err, closeErr)
	}

	repeat := filepath.Join(dir, "fixture-repeat.stl")
	rerepair := filepath.Join(dir, "fixture-rerepair.stl")
	for _, paths := range [][2]string{{repeat, "testdata/broken.stl"}, {rerepair, out}} {
		cmd := exec.Command("go", "run", "../../cmd/mendifold", "repair", "--json", "--output", paths[0], paths[1])
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		raw, err := cmd.Output()
		var r struct {
			Version int `json:"schema_version"`
			Status  string
		}
		if err != nil || stderr.Len() != 0 || !bytes.HasSuffix(raw, []byte("\n")) || json.Unmarshal(raw, &r) != nil || r.Version != 1 || r.Status != "repaired" {
			t.Fatalf("fixture CLI repair: %v, stdout %q, stderr %q", err, raw, stderr.String())
		}
	}
	b := fileBytes(t, out)
	if !bytes.Equal(b, fileBytes(t, repeat)) || !bytes.Equal(b, fileBytes(t, rerepair)) {
		t.Fatal("fixture determinism or repair idempotence failed")
	}
	preview, view, err := Preview(t.Context(), fileBytes(t, "testdata/broken.stl"), "")
	if err != nil || !bytes.Equal(b, preview) || after == nil || view.Assessment != *after {
		t.Fatalf("desktop preview differs from CLI repair: %v, %+v, %+v", err, view.Assessment, after)
	}
	saved := filepath.Join(t.TempDir(), "saved.stl")
	if warning, err := NewPublisher().Publish(saved, preview); err != nil || warning != "" || !bytes.Equal(b, fileBytes(t, saved)) {
		t.Fatalf("saved preview differs from verified candidate: %v", err)
	}
	t.Logf("candidate %s SHA-256 %x", out, sha256.Sum256(b))
	check := exec.Command("python3", "-B", "verify/fixture.py", "testdata/broken.stl", "testdata/fixed.stl", out, ledgerPath)
	log, err := check.CombinedOutput()
	if err != nil {
		t.Fatalf("independent fixture check: %v\n%s", err, log)
	}
	t.Logf("independent fixture check\n%s", log)
}
