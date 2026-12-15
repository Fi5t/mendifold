//go:build ignore

// Run in a production Wails WebView with the same frontend as the packaged app.
package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var web embed.FS

//go:embed frontend/tests/performance.js
var exercise string

func main() {
	a := NewApp()
	result := make(chan string, 1)
	watchdog := time.AfterFunc(90*time.Second, func() { panic("viewer timeout") })
	defer watchdog.Stop()
	err := wails.Run(&options.App{
		Title: "Viewer performance test", Width: 1280, Height: 800,
		AssetServer: &assetserver.Options{Assets: web}, Bind: []interface{}{a},
		OnStartup: func(ctx context.Context) {
			a.startup(ctx)
			runtime.EventsOn(ctx, "timings", func(args ...interface{}) { fmt.Println(args...) })
			runtime.EventsOnce(ctx, "finished", func(args ...interface{}) {
				result <- fmt.Sprint(args...)
				runtime.Quit(ctx)
			})
		},
		OnDomReady: func(ctx context.Context) {
			runtime.WindowExecJS(ctx, fmt.Sprintf("window.forceSoftware = %t;\n", os.Getenv("SOFTWARE") == "1")+exercise)
		},
	})
	if err != nil {
		panic(err)
	}
	select {
	case message := <-result:
		if message != "ok" {
			panic(message)
		}
	default:
		panic("WebView closed before measurements")
	}
}
