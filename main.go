package main

import (
	"embed"

	"github.com/Fi5t/mendifold/internal/version"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed frontend/public/facet.png
var windowIcon []byte

func main() {
	app := NewApp()
	title := "Mendifold"
	if version.Version != "dev" {
		title += " " + version.Version
	}

	err := wails.Run(&options.App{
		Title:     title,
		Width:     1280,
		Height:    840,
		MinWidth:  840,
		MinHeight: 560,
		Linux: &linux.Options{
			Icon:             windowIcon,
			WebviewGpuPolicy: linux.WebviewGpuPolicyNever, // Preserve Wails' default for nil Linux options.
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
		},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 246, G: 248, B: 250, A: 255},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
