package main

import (
	"embed"
	"log"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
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

	// macOS needs a menu bar for editing shortcuts and Cmd+Q (see applicationMenu);
	// Windows and Linux keep the window without one.
	var appMenu *menu.Menu
	if goruntime.GOOS == "darwin" {
		appMenu = applicationMenu(app)
	}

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
		Menu:             appMenu,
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
