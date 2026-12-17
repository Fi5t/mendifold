package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/Fi5t/mendifold/internal/mesh"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Only the broken model is bundled. Sample uses the same engine as a dropped file.
//
//go:embed internal/mesh/testdata/broken.stl
var sample []byte

const maxInput = 24_000_000

var errSize = errors.New("the viewer supports files up to 24 MB. Use the CLI for larger files")

// Document contains display data only. The renderer cannot supply bytes to Save.
type Document struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Mesh mesh.View `json:"mesh"`
}

type snapshot struct {
	id, name string
	data     []byte
}

type operation struct {
	job    string
	ctx    context.Context
	cancel context.CancelFunc
}

// Wails serializes the document after the Go method returns. Retain one
// rollback point for a cancellation during that interval, without render data.
type rollback struct {
	job               string
	source, candidate snapshot
}

type App struct {
	publisher    mesh.Publisher
	chooseInput  func() (string, error)
	chooseOutput func(string) (string, error)
	progress     func(job, stage string)
	dialog       sync.Mutex

	// Wails methods can run concurrently. Never hold mu during analysis or dialogs.
	mu                  sync.Mutex
	active              *operation
	serial              uint64
	source, candidate   snapshot
	previous            rollback
	dropToken, dropPath string
}

func NewApp() *App {
	return &App{publisher: mesh.NewPublisher(), progress: func(string, string) {}}
}

func (a *App) startup(ctx context.Context) {
	filters := []runtime.FileFilter{{DisplayName: "STL models", Pattern: "*.stl;*.STL"}}
	a.chooseInput = func() (string, error) {
		return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{Title: "Open STL", Filters: filters})
	}
	a.chooseOutput = func(name string) (string, error) {
		return runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{Title: "Save repaired copy to a new file", DefaultFilename: name, Filters: filters})
	}
	a.progress = func(job, stage string) {
		runtime.EventsEmit(ctx, "progress", map[string]string{"job": job, "stage": stage})
	}
	runtime.OnFileDrop(ctx, func(_, _ int, paths []string) {
		runtime.EventsEmit(ctx, "stl-drop", a.queueDrop(paths))
	})
}

func (a *App) Cancel(job string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != nil && a.active.job == job {
		a.active.cancel()
	}
	if job != "" && a.previous.job == job {
		a.source, a.candidate = a.previous.source, a.previous.candidate
		a.previous = rollback{}
	}
}

func (a *App) begin(job string) *operation {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.beginLocked(job)
}

func (a *App) beginLocked(job string) *operation {
	if a.active != nil {
		a.active.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	op := &operation{job, ctx, cancel}
	a.active = op
	return op
}

func (a *App) finish(op *operation) {
	a.mu.Lock()
	defer a.mu.Unlock()
	op.cancel()
	if a.active == op {
		a.active = nil
	}
}

// Commit only after successful analysis. Invalid loads preserve the previous
// selection, and a late result can never replace a newer request.
func (a *App) commit(op *operation, s snapshot, v mesh.View, parent string) (*Document, error) {
	if err := checkViewerRange(v); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := op.ctx.Err(); err != nil {
		return nil, err
	}
	if parent != "" && parent != a.source.id {
		return nil, errors.New("source changed during repair")
	}
	a.previous = rollback{op.job, a.source, a.candidate}
	a.serial++
	s.id = strconv.FormatUint(a.serial, 10)
	if parent != "" {
		a.candidate = s
	} else {
		a.source = s
		a.candidate = snapshot{}
	}
	return &Document{s.id, s.name, v}, nil
}

func (a *App) inspect(op *operation, name string, data []byte) (*Document, error) {
	if len(data) > maxInput {
		return nil, errSize
	}
	const maxTriangles = 150_000
	const tooMany = "the viewer supports up to 150,000 triangles. Use the CLI for larger meshes"
	if len(data) >= 84 {
		n := binary.LittleEndian.Uint32(data[80:84])
		if n > maxTriangles && 84+50*uint64(n) == uint64(len(data)) {
			return nil, errors.New(tooMany)
		}
	}
	a.progress(op.job, "Checking triangles and edges…")
	view, err := mesh.Inspect(op.ctx, data)
	if err != nil {
		return nil, fmt.Errorf("cannot inspect STL: %w", err)
	}
	if view.Count > maxTriangles {
		return nil, errors.New(tooMany)
	}
	return a.commit(op, snapshot{name: name, data: data}, view, "")
}

// Projection divides the viewport size times zoom by the model span.
// At 1e-292 even twice that scale fits in float64 for a 32-bit viewport
// at maximum zoom (1e6). A collapsed model uses the viewer's unit span.
func checkViewerRange(view mesh.View) error {
	var low, high [3]float64
	for i, point := range view.Points {
		for axis, value := range point {
			if value < -1e40 || value > 1e40 {
				return errors.New("coordinates exceed the viewer range. Use the CLI for this model")
			}
			if i == 0 || value < low[axis] {
				low[axis] = value
			}
			if i == 0 || value > high[axis] {
				high[axis] = value
			}
		}
	}
	extent := max(high[0]-low[0], high[1]-low[1], high[2]-low[2])
	if extent > 0 && extent < 1e-292 {
		return errors.New("model is too small for the viewer. Use the CLI for this model")
	}
	return nil
}

func (a *App) Sample(job string) (*Document, error) {
	op := a.begin(job)
	defer a.finish(op)
	return a.inspect(op, "broken.stl", sample)
}

func (a *App) Import(job, name, encoded string) (*Document, error) {
	op := a.begin(job)
	defer a.finish(op)
	if len(encoded) > base64.StdEncoding.EncodedLen(maxInput) {
		return nil, errSize
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == ".." || name == "/" || strings.ContainsRune(name, 0) {
		return nil, errors.New("invalid file name")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("incomplete file transfer. Try Open STL")
	}
	return a.inspect(op, name, data)
}

func (a *App) Open(job string) (*Document, error) {
	if !a.dialog.TryLock() {
		return nil, errors.New("a file dialog is already open")
	}
	op := a.begin(job)
	defer a.finish(op)
	path, err := a.chooseInput()
	a.dialog.Unlock()
	if op.ctx.Err() != nil {
		return nil, op.ctx.Err()
	}
	if err != nil || path == "" {
		return nil, err
	}
	return a.readFile(op, path)
}

// A drop passes a one-use handle through the UI, never a file path supplied
// by the caller. A second drop invalidates the first handle.
func (a *App) queueDrop(paths []string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.serial++
	a.dropToken = "drop-" + strconv.FormatUint(a.serial, 10)
	a.dropPath = ""
	if len(paths) == 1 && filepath.IsAbs(paths[0]) {
		a.dropPath = paths[0]
	}
	return a.dropToken
}

func (a *App) Drop(job, token string) (*Document, error) {
	a.mu.Lock()
	if token == "" || a.dropToken != token {
		a.mu.Unlock()
		return nil, errors.New("drop expired. Try dropping the file again")
	}
	path := a.dropPath
	a.dropToken, a.dropPath = "", ""
	a.mu.Unlock()
	if path == "" {
		return nil, errors.New("drop one STL file at a time or use Open STL")
	}
	op := a.begin(job)
	defer a.finish(op)
	return a.readFile(op, path)
}

func (a *App) readFile(op *operation, path string) (*Document, error) {
	a.progress(op.job, "Reading STL…")
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("select a regular STL file")
	}
	if info.Size() > maxInput {
		return nil, errSize
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxInput+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	return a.inspect(op, filepath.Base(path), data)
}

type PreviewResult struct {
	Source    string        `json:"source"`
	Candidate *Document     `json:"candidate,omitempty"`
	Refusal   *mesh.Refusal `json:"refusal,omitempty"`
}

// Preview retains the original error-based bridge contract.
func (a *App) Preview(job, source, format string) (*Document, error) {
	result, err := a.PreviewGuided(job, source, format)
	if err != nil {
		return nil, err
	}
	if result.Refusal != nil {
		return nil, result.Refusal
	}
	return result.Candidate, nil
}

// PreviewGuided keeps geometry refusals separate from canceled jobs and
// transport errors. Only a verified candidate can acquire a document ID.
func (a *App) PreviewGuided(job, source, format string) (*PreviewResult, error) {
	return a.preview(job, source, format, "Repairing and verifying serialized geometry…", mesh.Preview)
}

// PreviewHole is a separate explicit request. Missing or invalid point IDs
// must go through the hole verifier as well, never through ordinary repair.
func (a *App) PreviewHole(job, source, format string, vertices []int) (*PreviewResult, error) {
	return a.preview(job, source, format, "Checking the opening and verifying the added face…",
		func(ctx context.Context, data []byte, format string) ([]byte, mesh.View, error) {
			return mesh.PreviewHole(ctx, data, format, vertices)
		})
}

func (a *App) preview(job, source, format, stage string,
	prepare func(context.Context, []byte, string) ([]byte, mesh.View, error)) (*PreviewResult, error) {
	a.mu.Lock()
	s := a.source
	if job == "" || source == "" || s.id != source {
		a.mu.Unlock()
		return nil, errors.New("source changed. Open the model again")
	}
	op := a.beginLocked(job)
	a.mu.Unlock()
	defer a.finish(op)
	a.progress(job, stage)
	data, view, err := prepare(op.ctx, s.data, format)
	if err != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		if canceled := op.ctx.Err(); canceled != nil {
			return nil, canceled
		}
		if a.source.id != source {
			return nil, errors.New("source changed during repair")
		}
		var refusal *mesh.Refusal
		if errors.As(err, &refusal) {
			// A current refusal retires the last preview. Retain only the
			// same delivery rollback that a successful commit would keep.
			a.previous = rollback{op.job, a.source, a.candidate}
			a.candidate = snapshot{}
			return &PreviewResult{Source: source, Refusal: refusal}, nil
		}
		return nil, err
	}
	name := strings.TrimSuffix(s.name, filepath.Ext(s.name)) + "-repaired.stl"
	doc, err := a.commit(op, snapshot{name: name, data: data}, view, source)
	if err != nil {
		return nil, err
	}
	return &PreviewResult{Source: source, Candidate: doc}, nil
}

type ScanResult struct {
	Document string                  `json:"document"`
	Pairs    uint64                  `json:"pairs"`
	Faces    int                     `json:"faces"`
	Examples [][2]int                `json:"examples"`
	Drawable [][2]int                `json:"drawable"`
	Shells   []mesh.ShellOrientation `json:"shells,omitzero"`
}

// Scan reads an existing snapshot without installing a document or consuming
// the rollback point used by loads and repair previews.
func (a *App) Scan(job, document string) (*ScanResult, error) {
	return a.scan(job, document, false)
}

// ScanSolids also checks orientation under the independent solids assumption.
func (a *App) ScanSolids(job, document string) (*ScanResult, error) {
	return a.scan(job, document, true)
}

func (a *App) scan(job, document string, solids bool) (*ScanResult, error) {
	stage := "Checking the whole mesh for intersections…"
	if solids {
		stage = "Checking intersections and shell orientation…"
	}
	return readScan(a, job, document, stage, func(ctx context.Context, data []byte) (*ScanResult, error) {
		hits, drawable, shells, err := mesh.ScanView(ctx, data, solids)
		if err != nil {
			return nil, err
		}
		return &ScanResult{
			Document: document, Pairs: hits.Pairs, Faces: hits.Faces,
			Examples: hits.Examples, Drawable: drawable, Shells: shells,
		}, nil
	})
}

type NearResult struct {
	Document     string         `json:"document"`
	NearVertices mesh.Proximity `json:"near_vertices"`
}

func (a *App) ScanNear(job, document string) (*NearResult, error) {
	return readScan(a, job, document, "Checking boundary vertices for small gaps…", func(ctx context.Context, data []byte) (*NearResult, error) {
		in, err := mesh.Parse(ctx, data)
		if err != nil {
			return nil, err
		}
		near, err := in.NearVertices(ctx)
		if err != nil {
			return nil, err
		}
		return &NearResult{Document: document, NearVertices: near}, nil
	})
}

// Resolve both scan types against an immutable snapshot and check its
// lifetime again before exposing any measurements to the viewer.
func readScan[T any](a *App, job, document, stage string, scan func(context.Context, []byte) (*T, error)) (*T, error) {
	a.mu.Lock()
	s := a.source
	if document == a.candidate.id {
		s = a.candidate
	}
	if job == "" || document == "" || document != s.id {
		a.mu.Unlock()
		return nil, errors.New("select the current model before scanning")
	}
	op := a.beginLocked(job)
	a.mu.Unlock()
	defer a.finish(op)

	a.progress(job, stage)
	result, err := scan(op.ctx, s.data)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := op.ctx.Err(); err != nil {
		return nil, err
	}
	if a.source.id != document && a.candidate.id != document {
		return nil, errors.New("model changed during scan")
	}
	return result, nil
}

type SaveResult struct {
	Path    string `json:"path"`
	Warning string `json:"warning,omitempty"`
}

func (a *App) Save(candidate string) (SaveResult, error) {
	if !a.dialog.TryLock() {
		return SaveResult{}, errors.New("a file dialog is already open")
	}
	defer a.dialog.Unlock()
	a.mu.Lock()
	c := a.candidate
	a.mu.Unlock()
	if candidate == "" || c.id != candidate {
		return SaveResult{}, errors.New("preview this repair before saving")
	}
	path, err := a.chooseOutput(c.name)
	if err != nil || path == "" {
		return SaveResult{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.candidate.id != candidate {
		return SaveResult{}, errors.New("preview changed. Choose Save again")
	}
	warning, err := a.publisher.Publish(path, c.data)
	if err != nil {
		return SaveResult{}, fmt.Errorf("cannot save copy to %s: %w", path, err)
	}
	return SaveResult{Path: path, Warning: warning}, nil
}
