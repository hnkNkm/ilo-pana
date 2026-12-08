package main

import (
	"testing"

	"github.com/wailsapp/wails/v2/pkg/menu"
)

func TestApplicationMenuHasTheStandardMenusAndAFileMenu(t *testing.T) {
	m := applicationMenu(&App{})
	var roles []menu.Role
	var labels []string
	for _, item := range m.Items {
		if item.Role != 0 {
			roles = append(roles, item.Role)
		} else {
			labels = append(labels, item.Label)
		}
	}
	// App menu (Quit), Edit (Cmd+C/V/X/A/Z) and Window must be there, in the usual order.
	if len(roles) != 3 || roles[0] != menu.AppMenuRole || roles[1] != menu.EditMenuRole || roles[2] != menu.WindowMenuRole {
		t.Errorf("role menus = %v, want App, Edit, Window", roles)
	}
	if len(labels) != 1 || labels[0] != "File" {
		t.Errorf("custom menus = %v, want just File", labels)
	}
	if m.Items[0].Role != menu.AppMenuRole || m.Items[2].Role != menu.EditMenuRole {
		t.Error("the application menu must come first, with File between it and Edit")
	}
}

// The page owns Cmd+T/W/S: a menu accelerator would take the key before the
// page sees it, and a role that closes the window would quit the app on Cmd+W.
func TestFileMenuLeavesTheKeysToThePage(t *testing.T) {
	m := applicationMenu(&App{})
	file := m.Items[1].SubMenu
	if file == nil {
		t.Fatal("File has no submenu")
	}
	for _, item := range file.Items {
		if item.Accelerator != nil {
			t.Errorf("%q has an accelerator; shortcuts belong to the page", item.Label)
		}
		if item.Role != 0 {
			t.Errorf("%q is a role item; there must be no Close Window", item.Label)
		}
	}
}

func TestFileMenuItemsTellThePage(t *testing.T) {
	var events [][2]any
	app := &App{emit: func(event string, data ...any) { events = append(events, [2]any{event, data[0]}) }}
	file := applicationMenu(app).Items[1].SubMenu

	want := map[string]string{
		"New Tab":            menuNewTab,
		"Close Tab":          menuCloseTab,
		"Save Request…":      menuSave,
		"Keyboard Shortcuts": menuShortcuts,
	}
	for _, item := range file.Items {
		action, ok := want[item.Label]
		if !ok {
			continue // separator
		}
		events = nil
		item.Click(&menu.CallbackData{MenuItem: item})
		if len(events) != 1 || events[0][0] != menuEvent || events[0][1] != action {
			t.Errorf("%q sent %v, want %s %s", item.Label, events, menuEvent, action)
		}
		delete(want, item.Label)
	}
	if len(want) != 0 {
		t.Errorf("menu items missing: %v", want)
	}
}

func TestMenuActionBeforeTheWindowExistsIsHarmless(t *testing.T) {
	(&App{}).menuAction(menuNewTab) // no context, no emitter: must not panic
}
