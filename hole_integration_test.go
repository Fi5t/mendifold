package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Inputs deliberately have zero normals. A successful fill must regenerate
// them without changing the order or winding of any existing record.
func holeBinary(faces []solidFacet) []byte {
	data := make([]byte, 84+50*len(faces))
	binary.LittleEndian.PutUint32(data[80:], uint32(len(faces)))
	for i, face := range faces {
		offset := 84 + 50*i + 12
		for _, p := range face {
			for _, x := range p {
				binary.LittleEndian.PutUint32(data[offset:], math.Float32bits(float32(x)))
				offset += 4
			}
		}
	}
	return data
}

type holeRecord struct {
	normal solidPoint
	face   solidFacet
}

// Decode actual Save output independently of the engine and renderer.
func holeRecords(t *testing.T, data []byte, bin bool, count int) []holeRecord {
	t.Helper()
	records := make([]holeRecord, count)
	if bin {
		if len(data) != 84+50*count || int(binary.LittleEndian.Uint32(data[80:])) != count {
			t.Fatalf("expected %d binary records, got %d bytes", count, len(data))
		}
		for i := range records {
			var vectors [4][3]float32
			if err := binary.Read(bytes.NewReader(data[84+i*50:]), binary.LittleEndian, &vectors); err != nil {
				t.Fatal(err)
			}
			for j, dst := range []*solidPoint{&records[i].normal, &records[i].face[0], &records[i].face[1], &records[i].face[2]} {
				for k, value := range vectors[j] {
					dst[k] = float64(value)
				}
			}
		}
		return records
	}

	header, body, ok := strings.Cut(string(data), "\n")
	if !ok || !strings.HasPrefix(header, "solid") {
		t.Fatal("missing ASCII STL header")
	}
	fields := strings.Fields(body)
	token := func(want string) {
		t.Helper()
		if len(fields) == 0 || fields[0] != want {
			t.Fatalf("expected ASCII token %q, remaining fields %q", want, fields)
		}
		fields = fields[1:]
	}
	vector := func() (p solidPoint) {
		t.Helper()
		if len(fields) < 3 {
			t.Fatal("truncated ASCII vector")
		}
		for k := range p {
			x, err := strconv.ParseFloat(fields[k], 64)
			if err != nil {
				t.Fatal(err)
			}
			p[k] = x
		}
		fields = fields[3:]
		return p
	}
	for i := range records {
		token("facet")
		token("normal")
		records[i].normal = vector()
		token("outer")
		token("loop")
		for j := range records[i].face {
			token("vertex")
			records[i].face[j] = vector()
		}
		token("endloop")
		token("endfacet")
	}
	token("endsolid")
	if slices.Contains(fields, "facet") {
		t.Fatal("extra ASCII records")
	}
	return records
}

func holeOpen(t *testing.T, app *App, name string, data []byte) *Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".stl")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
			t.Errorf("source changed: %v", err)
		}
	})
	app.chooseInput = func() (string, error) { return path, nil }
	src, err := app.Open("open-" + name)
	if err != nil || src == nil || src.ID == "" {
		t.Fatalf("open: %+v, %v", src, err)
	}
	return src
}

// Resolve the known missing face against this document's point table.
func holeIDs(t *testing.T, src *Document, face solidFacet) []int {
	t.Helper()
	var ids []int
	for _, p := range face {
		id := slices.IndexFunc(src.Mesh.Points, func(q []float64) bool { return slices.Equal(q, p[:]) })
		if id < 0 {
			t.Fatalf("source is missing %v", p)
		}
		ids = append(ids, id)
	}
	return ids
}

func holeCandidate(t *testing.T, app *App, job, source, format string, ids []int) *Document {
	t.Helper()
	got, err := app.PreviewHole(job, source, format, ids)
	if err != nil || got == nil || got.Source != source || got.Refusal != nil || got.Candidate == nil {
		t.Fatalf("preview %v: %+v, %v", ids, got, err)
	}
	doc := got.Candidate
	if doc.ID == "" || doc.ID == source {
		t.Fatalf("invalid candidate ID %q for source %q", doc.ID, source)
	}
	return doc
}

func holeUnsavable(t *testing.T, app *App, id string) {
	t.Helper()
	app.chooseOutput = func(string) (string, error) {
		t.Errorf("opened save dialog for %q", id)
		return "", nil
	}
	if saved, err := app.Save(id); err == nil || saved.Path != "" {
		t.Errorf("saved invalid handle %q: %+v, %v", id, saved, err)
	}
}

func holeRefusal(t *testing.T, app *App, source, format string, ids []int, faces []solidFacet) {
	t.Helper()
	got, err := app.PreviewHole("refuse", source, format, ids)
	if err != nil || got == nil || got.Source != source || got.Candidate != nil || got.Refusal == nil {
		t.Fatalf("expected refusal for %v: %+v, %v", ids, got, err)
	}
	r := got.Refusal
	if r.Operation != "fill" || r.Cause == "" || strings.TrimSpace(r.Explanation) == "" || strings.TrimSpace(r.Action) == "" || r.Locations == nil {
		t.Fatalf("incomplete fill guidance: %+v", *r)
	}
	for _, loc := range r.Locations {
		if loc.Record < 0 || loc.Record >= len(faces) || len(loc.Points) == 0 {
			t.Fatalf("invalid source location %+v", loc)
		}
		for _, p := range loc.Points {
			if len(p) != 3 || !slices.Contains(faces[loc.Record][:], solidPoint(p)) {
				t.Fatalf("location %+v not on source record %v", loc, faces[loc.Record])
			}
		}
	}
	holeUnsavable(t, app, source)
}

// Successful controls are disjoint tetrahedra. Each contributes four
// vertices, four faces and six edges. The expected volume is scaled by six.
func checkHoleSave(t *testing.T, app *App, doc *Document, bin bool, original []solidFacet, capFace solidFacet, wantSixVolume float64) {
	t.Helper()
	// Only byte identity needs a look inside the session. Document exposes
	// the view but no STL bytes. All geometry checks use the file on disk.
	app.mu.Lock()
	id, retained := app.candidate.id, bytes.Clone(app.candidate.data)
	app.mu.Unlock()
	if id != doc.ID {
		t.Fatalf("retained candidate %q, expected preview %q", id, doc.ID)
	}
	data := scanSave(t, app, doc.ID)
	if !bytes.Equal(data, retained) {
		t.Fatal("saved STL differs from the retained preview bytes")
	}
	if !bytes.Equal(data, scanSave(t, app, doc.ID)) {
		t.Fatal("repeated Save changed bytes")
	}
	n := len(original) + 1
	records := holeRecords(t, data, bin, n)
	v := doc.Mesh
	a := v.Assessment
	if v.Binary != bin || v.Count != n || len(v.Faces) != n || a.Triangles != n || !a.EdgeValid ||
		a.BoundaryEdges != 0 || a.DisconnectedVertexLinks != 0 || a.StoredNormalMismatches != 0 || a.EdgeConnectedComponents != n/4 {
		t.Fatalf("wrong preview for %d records, binary=%t: %+v", n, bin, a)
	}
	links := make(map[solidPoint]map[solidPoint]solidPoint)
	var sixVolume float64
	for i, record := range records {
		f := record.face
		if i < len(original) && f != original[i] {
			t.Fatalf("record %d changed from %v to %v", i, original[i], f)
		}
		if i == len(original) {
			start := slices.Index(capFace[:], f[0])
			if start < 0 || f[1] != capFace[(start+1)%3] || f[2] != capFace[(start+2)%3] {
				t.Fatalf("last face %v, expected oriented cap %v", f, capFace)
			}
		}
		var area solidPoint
		for k := range area {
			j, l := (k+1)%3, (k+2)%3
			area[k] = (f[1][j]-f[0][j])*(f[2][l]-f[0][l]) - (f[1][l]-f[0][l])*(f[2][j]-f[0][j])
			sixVolume += area[k] * f[0][k]
			// Each corner supplies edge p->q and link arc q->r around p.
			p, q, r := f[k], f[j], f[l]
			if links[p] == nil {
				links[p] = make(map[solidPoint]solidPoint)
			}
			if _, used := links[p][q]; used {
				t.Fatalf("repeated directed edge %v -> %v", p, q)
			}
			links[p][q] = r
		}
		length := math.Hypot(math.Hypot(area[0], area[1]), area[2])
		for k, x := range record.normal {
			if !(math.Abs(x-area[k]/length) <= 1e-7) {
				t.Fatalf("record %d normal %v disagrees with area vector %v", i, record.normal, area)
			}
		}
	}
	if sixVolume != wantSixVolume || len(links) != n || a.Vertices != n || len(v.Points) != n {
		t.Fatalf("6V=%g, vertices=%d, want %g and %d", sixVolume, len(links), wantSixVolume, n)
	}
	checkHoleLinks(t, links, 6*(n/4))
	// Reopen separately for view parity after independently checking the bytes.
	if reopened := scanImport(t, NewApp(), "saved", string(data)); !reflect.DeepEqual(reopened.Mesh, v) {
		t.Fatal("saved mesh differs from preview")
	}
}

func checkHoleLinks(t *testing.T, links map[solidPoint]map[solidPoint]solidPoint, wantEdges int) {
	t.Helper()
	uses := 0
	for p, next := range links {
		var start solidPoint
		for q := range next {
			if _, ok := links[q][p]; !ok {
				t.Fatalf("unopposed %v -> %v", p, q)
			}
			start = q
			uses++
		}
		// Return to the starting neighbor for the first time after visiting all.
		q := start
		for i := range len(next) {
			r, ok := next[q]
			if !ok || (r == start) != (i == len(next)-1) {
				t.Fatalf("broken or disconnected link at %v", p)
			}
			q = r
		}
	}
	if uses != 2*wantEdges {
		t.Fatalf("got %d opposed edges, expected %d", uses/2, wantEdges)
	}
}

func TestPreviewHoleSelectedOnly(t *testing.T) {
	for _, tc := range []struct {
		name, format        string
		binaryInput, inward bool
		order               [3]int
	}{
		{"missing", "", false, false, [3]int{0, 1, 2}},
		{"reversed-selection", "", false, false, [3]int{0, 2, 1}},
		{"preserve-binary", "", true, false, [3]int{1, 0, 2}},
		{"to-ascii", "ascii", true, false, [3]int{1, 2, 0}},
		{"to-binary", "binary", false, false, [3]int{2, 0, 1}},
		{"inward", "", false, true, [3]int{2, 1, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := NewApp()
			f := solidTetra(solidPoint{}, 8, tc.inward)
			data := []byte(solidSTL(f[:3]))
			if tc.binaryInput {
				data = holeBinary(f[:3])
			}
			src := holeOpen(t, app, tc.name, data)
			if src.Mesh.Assessment.BoundaryEdges != 3 || src.Mesh.Binary != tc.binaryInput {
				t.Fatalf("unexpected opening: %+v", src.Mesh.Assessment)
			}
			if got, err := app.Preview("ordinary", src.ID, tc.format); err == nil || got != nil {
				t.Fatalf("ordinary repair accepted an opening: %+v, %v", got, err)
			} else if tc.name == "missing" {
				// SH2. Only the label changes. No selection is made for the vent.
				other := NewApp()
				vent := holeOpen(t, other, "intentional", data)
				doc, refusal := other.Preview("ordinary", vent.ID, "")
				if doc != nil || refusal == nil || refusal.Error() != err.Error() || !reflect.DeepEqual(vent.Mesh, src.Mesh) {
					t.Fatalf("identical openings gave different diagnostics: %v, %v", err, refusal)
				}
				holeUnsavable(t, other, vent.ID)
			}
			holeUnsavable(t, app, src.ID)
			ids := holeIDs(t, src, f[3])
			o := tc.order
			doc := holeCandidate(t, app, "selected", src.ID, tc.format, []int{ids[o[0]], ids[o[1]], ids[o[2]]})
			// The original path is already occupied. Save must allow a retry.
			app.chooseOutput = func(string) (string, error) { return app.chooseInput() }
			if result, err := app.Save(doc.ID); err == nil || result.Path != "" {
				t.Fatalf("save over source: %+v, %v", result, err)
			}
			volume := 512.0
			if tc.inward {
				volume = -volume
			}
			bin := tc.format == "binary" || tc.format == "" && tc.binaryInput
			checkHoleSave(t, app, doc, bin, f[:3], f[3], volume)
		})
	}
}

func TestPreviewHoleSelectionRequired(t *testing.T) {
	f := solidTetra(solidPoint{}, 8, false)
	app := NewApp()
	src := holeOpen(t, app, "selection", []byte(solidSTL(f[:3])))
	ids := holeIDs(t, src, f[3])
	for _, tc := range []struct {
		name      string
		selection []int
	}{
		{"missing", nil},
		{"empty", []int{}},
		{"short", ids[:2]},
		{"extra", append(slices.Clone(ids), ids[0])},
		{"duplicate", []int{ids[0], ids[1], ids[0]}},
		{"negative", []int{ids[0], ids[1], -1}},
		{"past-end", []int{ids[0], ids[1], len(src.Mesh.Points)}},
		{"non-boundary", holeIDs(t, src, f[0])},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holeRefusal(t, app, src.ID, "", tc.selection, f[:3])
		})
	}
}

// SH3. The second tetrahedron spans z=-1..1 through the interior of the
// absent z=0 face. Translate it down by one for coplanar overlap, two for clearance.
func TestPreviewHoleObstruction(t *testing.T) {
	for _, s := range []float64{0x1p-16, 1, 0x1p16} {
		for _, tc := range []struct {
			name string
			dz   float64
		}{{"piercing", 0}, {"coplanar", -1}, {"clear", -2}} {
			t.Run(fmt.Sprintf("%s/scale=%g", tc.name, s), func(t *testing.T) {
				f := solidTetra(solidPoint{}, 8*s, false)
				a, b := solidPoint{s, s, (tc.dz - 1) * s}, solidPoint{s, s, (tc.dz + 1) * s}
				c, d := solidPoint{2 * s, s, b[2]}, solidPoint{s, 2 * s, b[2]}
				faces := []solidFacet{f[3], f[0], f[1], {b, c, d}, {a, d, c}, {a, b, d}, {a, c, b}}
				app := NewApp()
				src := holeOpen(t, app, "two-shells", []byte(solidSTL(faces)))
				scan, err := app.Scan("before", src.ID)
				if err != nil || scan == nil || scan.Pairs != 0 || src.Mesh.Assessment.BoundaryEdges != 3 {
					t.Fatalf("expected clean source apart from opening: %+v, %v", scan, err)
				}
				ids := holeIDs(t, src, f[2])
				if tc.dz != -2 {
					holeRefusal(t, app, src.ID, "", ids, faces)
					return
				}
				doc := holeCandidate(t, app, "clear", src.ID, "", ids)
				checkHoleSave(t, app, doc, false, faces, f[2], 514*s*s*s)
			})
		}
	}
}

func TestPreviewHoleUnsafe(t *testing.T) {
	f := solidTetra(solidPoint{}, 8, false)
	other := solidTetra(solidPoint{16}, 8, false)
	o, x, y, p := solidPoint{}, solidPoint{8}, solidPoint{0, 8}, solidPoint{1, 1}
	// Share the interior x edge. The other two tips lie below the source.
	b, c := solidPoint{0, -8}, solidPoint{0, 0, -8}
	shared := []solidFacet{{o, c, b}, {o, x, c}, {o, b, x}, {x, b, c}}
	for _, tc := range []struct {
		name      string
		faces     []solidFacet
		selection solidFacet
	}{
		{"lone-copy", f[3:], f[3]},
		{"closed", f, f[3]},
		{"four-edges", f[:2], f[0]},
		{"two-openings", slices.Concat(f[:3], other[:3]), f[3]},
		{"pinched-boundary", slices.Concat(f[:3], solidTetra(x, 4, false)), f[3]},
		{"pinched-interior", slices.Concat(f[:3], solidTetra(o, -4, false)), f[3]},
		{"overloaded-edge", slices.Concat(f[:3], shared), f[3]},
		{"winding", []solidFacet{f[0], f[1], {o, x, y}}, f[3]},
		{"duplicate", []solidFacet{f[0], f[1], f[2], f[1]}, f[3]},
		{"flat-record", []solidFacet{f[0], f[1], f[2], {o, o, x}}, f[3]},
		{"zero-volume", []solidFacet{{p, o, x}, {p, x, y}, {p, y, o}}, solidFacet{o, y, x}},
		{"collinear-boundary", []solidFacet{{p, o, x}, {p, x, {4}}, {p, {4}, o}}, solidFacet{o, {4}, x}},
		{"retained-crossing", slices.Concat(f[:3], other, solidTetra(solidPoint{17, 1, 1}, 8, false)), f[3]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := NewApp()
			src := holeOpen(t, app, tc.name, []byte(solidSTL(tc.faces)))
			holeRefusal(t, app, src.ID, "", holeIDs(t, src, tc.selection), tc.faces)
			if scan, err := app.Scan("after", src.ID); err != nil || scan == nil || scan.Document != src.ID {
				t.Fatalf("lost source after refusal: %+v, %v", scan, err)
			}
		})
	}
}

func TestPreviewHoleConversion(t *testing.T) {
	for _, tc := range []struct {
		name   string
		origin float64
		extra  []solidFacet
	}{
		// At 2^26 the +1 tip rounds onto the origin in binary32.
		{"collapse", 0x1p26, nil},
		// Every vertex stays distinct, but x coordinates lose the offset.
		{"drift", 1 + 0x1p-25, nil},
		// Only the untouched shell moves. Its volume cancels the first
		// shell's, so the lossless control also requires per-shell checks.
		{"remote-drift", 0, solidTetra(solidPoint{8 + 0x1p-25}, 1, true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := NewApp()
			f := solidTetra(solidPoint{tc.origin}, 1, false)
			f[2], f[3] = f[3], f[2] // The missing face contains the x edge.
			faces := slices.Concat(f[:3], tc.extra)
			src := holeOpen(t, app, tc.name, []byte(solidSTL(faces)))
			ids := holeIDs(t, src, f[3])
			prior := holeCandidate(t, app, "preserve", src.ID, "", ids)
			wantSixVolume := 1.0
			if len(tc.extra) > 0 {
				wantSixVolume = 0
			}
			checkHoleSave(t, app, prior, false, faces, f[3], wantSixVolume)
			holeRefusal(t, app, src.ID, "binary", ids, faces)
			holeUnsavable(t, app, prior.ID)
			retry := holeCandidate(t, app, "retry", src.ID, "ascii", ids)
			if retry.ID == prior.ID {
				t.Fatal("reused the retired handle")
			}
		})
	}
}

func TestPreviewHoleJobs(t *testing.T) {
	f := solidTetra(solidPoint{}, 8, false)
	app := NewApp()
	src := holeOpen(t, app, "jobs", []byte(solidSTL(f[:3])))
	ids := holeIDs(t, src, f[3])
	prior := holeCandidate(t, app, "first", src.ID, "", ids)
	saved := scanSave(t, app, prior.ID)
	checkPrior := func() {
		t.Helper()
		if !bytes.Equal(saved, scanSave(t, app, prior.ID)) {
			t.Fatal("previous candidate changed")
		}
	}

	// Simulate cancellation between commit and delivery of each branch.
	late := holeCandidate(t, app, "late", src.ID, "binary", ids)
	holeUnsavable(t, app, prior.ID)
	app.Cancel("late")
	holeUnsavable(t, app, late.ID)
	checkPrior()
	holeRefusal(t, app, src.ID, "", nil, f[:3])
	holeUnsavable(t, app, prior.ID)
	app.Cancel("refuse")
	checkPrior()

	var replacement, current *Document
	app.progress = func(job, _ string) {
		switch job {
		case "cancel":
			app.Cancel(job)
		case "replace":
			next := solidTetra(solidPoint{16}, 8, false)
			replacement = scanImport(t, app, "load", solidSTL(next[:3]))
			if replacement.ID == src.ID || !slices.Equal(ids, holeIDs(t, replacement, next[3])) {
				t.Fatal("expected fresh source with identical selection indices")
			}
			current = holeCandidate(t, app, "new", replacement.ID, "", ids)
		}
	}
	if got, err := app.PreviewHole("cancel", src.ID, "", ids); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %+v, %v", got, err)
	}
	checkPrior()
	if got, err := app.PreviewHole("replace", src.ID, "", nil); got != nil || !errors.Is(err, context.Canceled) || current == nil {
		t.Fatalf("superseded refusal: %+v, %v", got, err)
	}
	app.Cancel("replace")
	holeUnsavable(t, app, prior.ID)
	fresh := scanSave(t, app, current.ID)
	for _, tc := range []struct{ job, source, format string }{
		{"stale", src.ID, ""},
		{"candidate", current.ID, ""},
		{"", replacement.ID, ""},
		{"no-source", "", ""},
		{"invalid-format", replacement.ID, "other"},
	} {
		if got, err := app.PreviewHole(tc.job, tc.source, tc.format, ids); got != nil || err == nil {
			t.Errorf("invalid request %+v returned %+v, %v", tc, got, err)
		}
	}
	if bytes.Equal(fresh, saved) || !bytes.Equal(fresh, scanSave(t, app, current.ID)) {
		t.Fatal("stale job clobbered the replacement candidate")
	}
}
