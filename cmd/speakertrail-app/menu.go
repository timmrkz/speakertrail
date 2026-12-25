package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// UndoHow is what the Edit menu asks the page to do.
type UndoHow string

// Undo and Redo in the Edit menu.
const (
	undoIt UndoHow = "undo"
	redoIt UndoHow = "redo"
)

// appMenu is the menu Wails gives every app, with two changes: View has
// no Reload, and Undo and Redo in Edit belong to the app. Ported from FrameFairy's menu.go.
//
// The stock ones hand the keys to the web view, whose undo only knows
// about text being typed, and on macOS the menu takes Cmd+Z before the
// page ever sees it. Report a Problem keeps its own undo, since a
// dictation writes into its field and Clear empties it, see
// web/src/screens/Report.svelte. These send an event called undo, which
// Wails hands every window, and only the page Tim is in takes it, see
// onUndo in web/src/lib/api.ts. It decides: a field being typed in
// takes its own last step, kept by the page, see
// web/src/lib/fieldundo.ts, and anywhere else, or in a field showing
// what the app put in with no step of its own, the app takes back the
// last change Tim made, see internal/store/history.go.
func appMenu(app *application.App) *application.Menu {
	menu := application.NewMenu()
	if runtime.GOOS != "windows" {
		menu.AddRole(application.AppMenu)
	}
	addMenus(menu, app)
	return menu
}

// addMenus adds every menu after the app's own. That one reads the name of
// the app Wails runs, and no test has one, so the tests ask this.
func addMenus(menu *application.Menu, app *application.App) {
	menu.AddRole(application.FileMenu)
	edit := menu.AddSubmenu("Edit")
	tell := func(how UndoHow) {
		if w := app.Window.Current(); w != nil {
			undoEvent.to(emitterFunc(w.EmitEvent), how)
		}
	}
	edit.Add("Undo").SetAccelerator("CmdOrCtrl+z").OnClick(func(*application.Context) { tell(undoIt) })
	// Redo is Cmd+Y, the key most people know it by, and Ctrl+Y on Linux,
	// as in FrameFairy and as Tim asked, #71. Shift+Cmd+Z is not bound.
	edit.Add("Redo").SetAccelerator("CmdOrCtrl+y").OnClick(func(*application.Context) { tell(redoIt) })
	edit.AddSeparator()
	edit.AddRole(application.Cut)
	edit.AddRole(application.Copy)
	edit.AddRole(application.Paste)
	// The rest as the stock Edit menu has it.
	if runtime.GOOS == "darwin" {
		edit.AddRole(application.PasteAndMatchStyle)
		edit.AddRole(application.Delete)
		edit.AddRole(application.SelectAll)
		edit.AddSeparator()
		edit.AddRole(application.SpeechMenu)
	} else {
		edit.AddRole(application.Delete)
		edit.AddSeparator()
		edit.AddRole(application.SelectAll)
	}
	// The stock View menu without Reload and Force Reload. The window has
	// nothing to load again, the app tells it whatever changes, and Cmd+R
	// with the caret in a note threw the note away.
	view := menu.AddSubmenu("View")
	view.AddRole(application.ResetZoom)
	view.AddRole(application.ZoomIn)
	view.AddRole(application.ZoomOut)
	view.AddSeparator()
	view.AddRole(application.ToggleFullscreen)
	menu.AddRole(application.WindowMenu)
	menu.AddRole(application.HelpMenu)
}
