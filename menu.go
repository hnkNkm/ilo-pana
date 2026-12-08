package main

import (
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// menuEvent is the runtime event the application menu sends to the page; its
// payload is one of the menuAction values below.
const menuEvent = "menu:action"

// Actions of the File menu, handled by the page (frontend/src/lib/menu-actions.ts).
const (
	menuNewTab    = "new-tab"
	menuCloseTab  = "close-tab"
	menuSave      = "save-request"
	menuShortcuts = "keyboard-shortcuts"
)

// menuAction tells the page that a menu item was chosen. It does nothing
// before the window exists.
func (a *App) menuAction(action string) {
	if a.emit != nil {
		a.emit(menuEvent, action)
		return
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, menuEvent, action)
	}
}

// applicationMenu is the macOS menu bar. Wails leaves the bar empty when no
// menu is set, and then WebKit text fields lose Cmd+C/V/X/A/Z and there is no
// Cmd+Q. It holds the standard App, Edit and Window menus plus a File menu
// whose items have no accelerators on purpose: Cmd+T, Cmd+W, Cmd+S and
// friends stay with the page, which handles them itself (a menu key
// equivalent would also fire first and the page would never see the key).
// Window has no "Close Window", so Cmd+W closes a tab, not the application.
func applicationMenu(app *App) *menu.Menu {
	m := menu.NewMenu()
	m.Append(menu.AppMenu())

	file := m.AddSubmenu("File")
	file.AddText("New Tab", nil, func(*menu.CallbackData) { app.menuAction(menuNewTab) })
	file.AddText("Close Tab", nil, func(*menu.CallbackData) { app.menuAction(menuCloseTab) })
	file.AddSeparator()
	file.AddText("Save Request…", nil, func(*menu.CallbackData) { app.menuAction(menuSave) })
	file.AddSeparator()
	file.AddText("Keyboard Shortcuts", nil, func(*menu.CallbackData) { app.menuAction(menuShortcuts) })

	m.Append(menu.EditMenu())
	m.Append(menu.WindowMenu())
	return m
}
