package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// A table-driven transport check using the real executable and all import paths.
func TestDesktopCLIParity(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "check.exe")
	if output, err := exec.Command("go", "build", "-o", cli, "./cmd/mendifold").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, output)
	}
	for name, data := range map[string][]byte{"tetra": []byte(tetra), "sample": sample} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name+".stl")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			a := NewApp()
			a.chooseInput = func() (string, error) { return path, nil }
			opened, err := a.Open("open")
			if err != nil {
				t.Fatal(err)
			}
			imported, err := a.Import("import", name, base64.StdEncoding.EncodeToString(data))
			if err != nil || !reflect.DeepEqual(imported.Mesh, opened.Mesh) {
				t.Fatal("Import differs from Open", err)
			}
			source, err := a.Drop("drop", a.queueDrop([]string{path}))
			if err != nil || !reflect.DeepEqual(source.Mesh, opened.Mesh) {
				t.Fatal("Drop differs from Open", err)
			}
			for _, format := range []string{"", "ascii", "binary"} {
				t.Run("output-"+format, func(t *testing.T) {
					dest := filepath.Join(t.TempDir(), "cli.stl")
					args := []string{"repair", "--json", "--output", dest, path}
					if format != "" {
						args = append(args, "--format", format)
					}
					raw, err := exec.Command(cli, args...).Output()
					if err != nil {
						t.Fatalf("CLI repair: %v %s", err, raw)
					}
					var report struct{ Before, After json.RawMessage }
					if err = json.Unmarshal(raw, &report); err != nil {
						t.Fatal(err)
					}
					preview, err := a.Preview("repair-"+format, source.ID, format)
					if err != nil {
						t.Fatal(err)
					}
					before, _ := json.Marshal(source.Mesh.Assessment)
					after, _ := json.Marshal(preview.Mesh.Assessment)
					if !bytes.Equal(before, report.Before) || !bytes.Equal(after, report.After) {
						t.Fatal("assessment mismatch")
					}
					output := filepath.Join(t.TempDir(), "desktop.stl")
					a.chooseOutput = func(string) (string, error) { return output, nil }
					if _, err = a.Save(preview.ID); err != nil {
						t.Fatal(err)
					}
					want, err := os.ReadFile(dest)
					if err != nil {
						t.Fatal(err)
					}
					got, err := os.ReadFile(output)
					if err != nil || !bytes.Equal(want, got) {
						t.Fatal("published bytes differ", err)
					}
				})
			}
		})
	}
}

// Check inclusive desktop intake limits. The binary model uses a grid of
// 37,500 separated tetrahedra, each consistently wound with four faces.
func TestViewerInclusiveLimits(t *testing.T) {
	if os.Getenv("MENDIFOLD_RUN_LIMITS") != "1" {
		t.Skip("set MENDIFOLD_RUN_LIMITS=1 for full-size input checks")
	}
	dir := t.TempDir()
	for _, name := range []string{"bytes", "triangles"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name+".stl")
			var data []byte
			want := 4
			if name == "bytes" {
				data = append([]byte(tetra), bytes.Repeat([]byte(" "), 24000000-len(tetra))...)
			} else {
				want = 150000
				buf := bytes.NewBuffer(make([]byte, 84, 84+want*50))
				binary.LittleEndian.PutUint32(buf.Bytes()[80:], uint32(want))
				for i := range want / 4 {
					x, y := float32(2*(i%250)), float32(2*(i/250))
					p := [4][3]float32{{x, y, 0}, {x + 1, y, 0}, {x, y + 1, 0}, {x, y, 1}}
					for _, face := range [][3]int{{0, 2, 1}, {0, 1, 3}, {1, 2, 3}, {2, 0, 3}} {
						rec := [4][3]float32{{}, p[face[0]], p[face[1]], p[face[2]]}
						if err := binary.Write(buf, binary.LittleEndian, rec); err != nil {
							t.Fatal(err)
						}
						buf.Write([]byte{0, 0})
					}
				}
				data = buf.Bytes()
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			a := NewApp()
			a.chooseInput = func() (string, error) { return path, nil }
			doc, err := a.Open(name)
			// The four-face ASCII input deliberately has one reversed face.
			if err != nil || doc.Mesh.Count != want || doc.Mesh.Assessment.EdgeValid != (name == "triangles") ||
				(name == "bytes" && len(doc.Mesh.Groups.Winding) != 3) {
				t.Fatal("inclusive limit", err)
			}
			payload, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%d input bytes, %d triangles, %d bytes across bridge", len(data), doc.Mesh.Count, len(payload))
		})
	}
}
