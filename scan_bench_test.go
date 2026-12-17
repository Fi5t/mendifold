package main

import (
	"encoding/base64"
	"os"
	"testing"
)

// Include snapshot parsing and drawable-index mapping, excluding the initial
// desktop load, repair and webview transport.
func BenchmarkDesktopScan(b *testing.B) {
	app := NewApp()
	source, err := app.Sample("sample")
	if err != nil {
		b.Fatal(err)
	}
	candidate, err := app.Preview("preview", source.ID, "")
	if err != nil {
		b.Fatal(err)
	}
	run := func(name, id string, pairs uint64, faces int) {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				result, err := app.Scan("scan", id)
				if err != nil || result.Pairs != pairs || result.Faces != faces ||
					len(result.Examples) != len(result.Drawable) {
					b.Fatalf("unexpected scan: %+v, %v", result, err)
				}
			}
		})
	}
	run("source", source.ID, 0, 0)
	run("repaired", candidate.ID, 0, 0)
	data, err := os.ReadFile("internal/mesh/testdata/fixed.stl")
	if err != nil {
		b.Fatal(err)
	}
	reference, err := app.Import("reference", "fixed.stl", base64.StdEncoding.EncodeToString(data))
	if err != nil {
		b.Fatal(err)
	}
	run("reference", reference.ID, 505, 411)
}
