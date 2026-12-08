package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Create an instance of the app structure
	app := NewApp()

	// Create application with options
	err := wails.Run(&options.App{
		Title:     "ilo-pana",
		Width:     1024,
		Height:    768,
		MinWidth:  900,
		MinHeight: 600,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		// Shown until the webview paints. Opaque white matches the light theme
		// (the default before a saved preference is applied) so a light UI never
		// flashes dark; the native frame follows the system appearance.
		BackgroundColour: &options.RGBA{R: 255, G: 255, B: 255, A: 255},
		Mac:              &mac.Options{Appearance: mac.DefaultAppearance},
		Windows:          &windows.Options{Theme: windows.SystemDefault},
		// Dropped files are read by the page itself (HTML5 File API), so no file
		// path ever reaches Go from the drop event and nothing path-based is bound.
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: false, DisableWebViewDrop: false},
		OnStartup:   app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		log.Fatalf("ilo-pana failed to start: %v", err)
	}
}
