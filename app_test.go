package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const triangle = "solid\nfacet normal 0 0 1 outer loop vertex 0 0 0 vertex 1 0 0 vertex 0 1 0 endloop endfacet\nendsolid"

type document struct {
	ID   string
	Name string
	Mesh struct {
		Count  int
		Binary bool
		Groups map[string][]struct {
			IDs  []int
			Uses int
		}
		Assessment struct {
			EdgeValid bool `json:"edge_valid"`
		}
	}
}

// Exercise the same exported method names, arguments and JSON shape as the webview.
func invoke(t *testing.T, app *App, name string, args ...string) (document, error) {
	t.Helper()
	method := reflect.ValueOf(app).MethodByName(name)
	if !method.IsValid() {
		t.Fatalf("missing Wails binding App.%s", name)
	}
	var params []reflect.Value
	for _, arg := range args {
		params = append(params, reflect.ValueOf(arg))
	}
	r := method.Call(params)
	if !r[1].IsNil() {
		return document{}, r[1].Interface().(error)
	}
	data, err := json.Marshal(r[0].Interface())
	if err != nil {
		t.Fatal(err)
	}
	var doc document
	if err = json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc, nil
}

func TestDroppedOpenSurface(t *testing.T) {
	a := NewApp()
	d, err := invoke(t, a, "Import", "first", "../../part.STL", base64.StdEncoding.EncodeToString([]byte(triangle)))
	if err != nil || d.ID == "" || d.Name != "part.STL" || d.Mesh.Count != 1 || d.Mesh.Binary || len(d.Mesh.Groups["open"]) != 3 {
		t.Fatalf("expected three selectable boundaries on part.STL, got %+v, %v", d, err)
	}
	if _, err = invoke(t, a, "Preview", "unsafe", d.ID, ""); err == nil {
		t.Fatal("preview offered for open surface")
	}
	if _, err = invoke(t, a, "Import", "bad", "bad.stl", "aW52YWxpZA=="); err == nil {
		t.Fatal("malformed STL was loaded")
	}
}

func TestSampleRoundTrip(t *testing.T) {
	a := NewApp()
	src, err := invoke(t, a, "Sample", "load")
	if err != nil || src.ID == "" || src.Mesh.Count != 28192 || len(src.Mesh.Groups["multi"]) != 128 || len(src.Mesh.Groups["contact"]) != 8 {
		t.Fatalf("wrong sample diagnostics, %v", err)
	}
	for _, edge := range src.Mesh.Groups["multi"] {
		if edge.Uses != 4 || len(edge.IDs) != 2 {
			t.Fatal("incomplete four-use edge")
		}
	}
	candidate, err := invoke(t, a, "Preview", "repair", src.ID, "")
	if err != nil || candidate.ID == src.ID || candidate.ID == "" || !candidate.Mesh.Binary || candidate.Mesh.Count != 28070 || !candidate.Mesh.Assessment.EdgeValid || len(candidate.Mesh.Groups["multi"]) != 0 || len(candidate.Mesh.Groups["contact"]) != 23 {
		t.Fatalf("verified preview missing, %v", err)
	}
	if _, err = invoke(t, a, "Preview", "recursive", candidate.ID, ""); err == nil {
		t.Fatal("candidate accepted as source")
	}
	path := filepath.Join(t.TempDir(), "reviewed.stl")
	a.chooseOutput = func(string) (string, error) { return path, nil }
	if _, err = a.Save(candidate.ID); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// SHA-256 of the CLI's binary repair of the bundled sample.
	const wantSHA256 = "741e9f4267c7ec734045a63fe94d136e7a9376a19eda551d47165aef21f7cdae"
	if sum := fmt.Sprintf("%x", sha256.Sum256(saved)); sum != wantSHA256 {
		t.Fatalf("saved desktop candidate differs from CLI sample: %s", sum)
	}
	a.chooseInput = func() (string, error) { return path, nil }
	reopened, err := invoke(t, a, "Open", "reopen")
	if err != nil || !reflect.DeepEqual(reopened.Mesh, candidate.Mesh) {
		t.Fatal("saved diagnostics differ from preview", err)
	}
}
