package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tetra = "solid\n" +
	"facet normal 0 0 0 outer loop vertex 0 0 0 vertex 0 1 0 vertex 1 0 0 endloop endfacet\n" +
	"facet normal 0 0 0 outer loop vertex 0 0 0 vertex 1 0 0 vertex 0 0 1 endloop endfacet\n" +
	"facet normal 0 0 0 outer loop vertex 0 0 0 vertex 0 1 0 vertex 0 0 1 endloop endfacet\n" +
	"facet normal 0 0 0 outer loop vertex 1 0 0 vertex 0 1 0 vertex 0 0 1 endloop endfacet\nendsolid"

func TestNativeSaveVerifiedSnapshot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "one.stl")
	if err := os.WriteFile(path, []byte(tetra), 0600); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	a.chooseInput = func() (string, error) { return path, nil }
	source, err := a.Open("load")
	if err != nil || source.Name != "one.stl" {
		t.Fatal(source, err)
	}
	// The source path is not an input to Preview, even if another app modifies it.
	if err = os.WriteFile(path, []byte("new contents"), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := a.Preview("preview", source.ID, "binary")
	if err != nil {
		t.Fatal(err)
	}
	a.chooseInput = func() (string, error) { return "", nil }
	if r, err := a.Open("cancel"); err != nil || r != nil {
		t.Fatal(r, err)
	}
	if _, err = a.Import("reject", "bad", "!"); err == nil {
		t.Fatal("invalid base64 accepted")
	}
	output := ""
	a.chooseOutput = func(s string) (string, error) {
		if s != "one-repaired.stl" {
			t.Errorf("unsafe name %q", s)
		}
		return output, nil
	}
	if p, err := a.Save(first.ID); p != (SaveResult{}) || err != nil {
		t.Fatal(p, err)
	}
	output = path
	if _, err = a.Save(first.ID); err == nil {
		t.Fatal("overwrote source")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "new contents" {
		t.Fatal("changed input", err)
	}
	output = filepath.Join(dir, "copy.stl")
	if p, err := a.Save(first.ID); p.Path != output || p.Warning != "" || err != nil {
		t.Fatal(p, err)
	}
	saved, err := os.ReadFile(output)
	if err != nil || len(saved) != 284 {
		t.Fatal("expected binary tetrahedron", err)
	}
	second, err := a.Preview("ascii", source.ID, "ascii")
	if err != nil {
		t.Fatal(err)
	}
	output = filepath.Join(dir, "second.stl")
	for _, id := range []string{"", source.ID, first.ID} {
		if _, err = a.Save(id); err == nil {
			t.Fatal("unverified or superseded save", id)
		}
	}
	if _, err = a.Save(second.ID); err != nil {
		t.Fatal(err)
	}
	saved, err = os.ReadFile(output)
	if err != nil || !bytes.HasPrefix(saved, []byte("solid")) {
		t.Fatal("wrong encoding", err)
	}
}

func TestCancellationAndStaleJobs(t *testing.T) {
	a := NewApp()
	data := base64.StdEncoding.EncodeToString([]byte(tetra))
	src, err := a.Import("one", "a.stl", data)
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	a.progress = func(job, stage string) {
		if stage != "" {
			events = append(events, job)
		}
		a.Cancel("repair")
	}
	if r, err := a.Preview("repair", src.ID, ""); r != nil || !errors.Is(err, context.Canceled) || len(events) == 0 || events[0] != "repair" {
		t.Fatal(r, err, events)
	}
	candidate, err := a.Preview("retry", src.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	// Replace the document while the native picker is open.
	a.chooseInput = func() (string, error) {
		if _, err := a.Import("new", "new.stl", data); err != nil {
			t.Fatal(err)
		}
		return "no-longer-relevant.stl", nil
	}
	if _, err = a.Open("old"); !errors.Is(err, context.Canceled) {
		t.Fatalf("superseded request: %v", err)
	}
	if _, err = a.Preview("invalid", src.ID, ""); err == nil {
		t.Fatal("stale preview")
	}
	if _, err = a.Save(candidate.ID); err == nil {
		t.Fatal("stale save")
	}
}

func TestCancelDuringResultDelivery(t *testing.T) {
	a := NewApp()
	data := base64.StdEncoding.EncodeToString([]byte(tetra))
	source, err := a.Import("first", "a.stl", data)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := a.Preview("repair", source.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	// A Wails call has returned but the UI is still decoding its large result.
	late, err := a.Import("late", "b.stl", data)
	if err != nil {
		t.Fatal(err)
	}
	a.Cancel("late")
	a.chooseOutput = func(string) (string, error) { return "", nil }
	if _, err := a.Save(candidate.ID); err != nil {
		t.Fatal("lost prior preview", err)
	}
	if _, err := a.Preview("retry", source.ID, ""); err != nil {
		t.Fatal("lost prior source", err)
	}
	if _, err := a.Preview("discarded", late.ID, ""); err == nil {
		t.Fatal("accepted cancelled result")
	}
	// Cancelling an obsolete job must leave a newer completed import alone.
	next, err := a.Import("new", "c.stl", data)
	if err != nil {
		t.Fatal(err)
	}
	a.Cancel("late")
	if _, err := a.Preview("again", next.ID, ""); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentInspectionReplacement(t *testing.T) {
	a := NewApp()
	started, resume := make(chan struct{}), make(chan struct{})
	a.progress = func(job, stage string) {
		if job == "old" {
			close(started)
			<-resume
		}
	}
	done := make(chan error, 1)
	go func() {
		_, err := a.Sample("old")
		done <- err
	}()
	<-started
	newer, err := a.Import("newer", "new.stl", base64.StdEncoding.EncodeToString([]byte(tetra)))
	close(resume)
	if oldErr := <-done; !errors.Is(oldErr, context.Canceled) {
		t.Fatalf("slow inspection escaped cancellation: %v", oldErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Preview("preview", newer.ID, ""); err != nil {
		t.Fatal(err)
	}
}

func TestUnrenderableRangeKeepsSelection(t *testing.T) {
	a := NewApp()
	src, err := a.Import("load", "ok.stl", base64.StdEncoding.EncodeToString([]byte(tetra)))
	if err != nil {
		t.Fatal(err)
	}
	extreme := strings.Replace(triangle, "vertex 1 ", "vertex 1e308 ", 1)
	if _, err := a.Import("huge", "huge.stl", base64.StdEncoding.EncodeToString([]byte(extreme))); err == nil {
		t.Fatal("accepted bounds that overflow the viewer scale")
	}
	if _, err := a.Preview("retry", src.ID, ""); err != nil {
		t.Fatal(err)
	}
}

func TestSaveCleanupWarning(t *testing.T) {
	a := NewApp()
	src, err := a.Import("load", "source.stl", base64.StdEncoding.EncodeToString([]byte(tetra)))
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := a.Preview("preview", src.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "copy.stl")
	a.chooseOutput = func(string) (string, error) { return dst, nil }
	var temp string
	a.publisher.Remove = func(name string) error {
		temp = name
		return os.ErrPermission
	}
	result, err := a.Save(candidate.ID)
	if err != nil {
		t.Fatal("cleanup failure reported as save failure", err)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]string
	if err := json.Unmarshal(raw, &response); err != nil || response["path"] != dst ||
		temp == "" || !strings.Contains(response["warning"], temp) {
		t.Fatalf("missing saved path or cleanup warning: %s", raw)
	}
	data, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(data, a.candidate.data) {
		t.Fatal("saved bytes differ from preview", err)
	}
}

func TestViewerExtent(t *testing.T) {
	a := NewApp()
	load := func(size string) (*Document, error) {
		data := strings.ReplaceAll(tetra, "1", size)
		return a.Import("load-"+size, "model.stl", base64.StdEncoding.EncodeToString([]byte(data)))
	}
	source, err := load("1")
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := a.Preview("preview", source.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []string{"1e-307", "9e-293"} {
		if doc, err := load(size); doc != nil || err == nil || !strings.Contains(err.Error(), "CLI") {
			t.Fatalf("extent %s: expected viewer range error with CLI guidance, got %v", size, err)
		}
	}
	a.chooseOutput = func(string) (string, error) { return filepath.Join(t.TempDir(), "copy.stl"), nil }
	if _, err := a.Save(candidate.ID); err != nil {
		t.Fatal("lost previous preview", err)
	}
	if _, err := a.Preview("retry", source.ID, ""); err != nil {
		t.Fatal("lost previous source", err)
	}
	for _, size := range []string{"1e-292", "0"} {
		if _, err := load(size); err != nil {
			t.Fatalf("supported extent %s: %v", size, err)
		}
	}
}

func TestChangedSelectionDuringSave(t *testing.T) {
	a := NewApp()
	data := base64.StdEncoding.EncodeToString([]byte(tetra))
	src, err := a.Import("one", "a.stl", data)
	if err != nil {
		t.Fatal(err)
	}
	c, err := a.Preview("preview", src.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "stale.stl")
	a.chooseOutput = func(string) (string, error) {
		if _, err := a.Import("two", "b.stl", data); err != nil {
			t.Fatal(err)
		}
		return out, nil
	}
	if _, err = a.Save(c.ID); err == nil {
		t.Fatal("published a stale preview")
	}
	if _, err = os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected file", err)
	}
}
