package main

// main.go: window + tray + bindings for 馨Cast.

import (
	_ "embed"
	"log"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

//go:embed resources/tray32.png
var trayIcon []byte

// TrayCmd tells the page about tray menu actions ("toggle").
var TrayCmd = mygo.NewEvent[string]("tray")

func main() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	service := NewPodcastService(dir)
	mygo.Bind(service)
	mygo.Use(updater.Plugin)

	quitting := false
	// A real quit (Cmd+Q on macOS, the updater's relaunch, OS session
	// end) must not be swallowed by the close-to-tray handler below.
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		quitting = true
	})
	mygo.App.OnQuitCanceled(func() {
		quitting = false
	})
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "馨Cast",
			Width:           1200,
			Height:          780,
			MinWidth:        860,
			MinHeight:       560,
			BackgroundColor: "#111114",
			StateKey:        "main",
			Frameless:       true,
			URL:             "/",
		})
		// Closing the window hides it to the tray so playback keeps
		// running; the tray menu's 退出 quits for real.
		win.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				e.PreventDefault()
				win.Hide()
			}
		})
		setupMediaBridge()
		// Dock click (macOS) with no visible window brings the main
		// window back; on Windows nothing fires this with the window
		// hidden, and the tray covers re-showing anyway.
		if runtime.GOOS == "darwin" {
			mygo.App.OnActivate(func(hasVisibleWindows bool) {
				if !hasVisibleWindows {
					win.Show()
				}
			})
		}
		if tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "xincast",
			Icon:    trayIcon,
			ToolTip: "馨Cast",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{ID: "show", Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) {
					win.Show()
				}},
				{ID: "toggle", Label: "播放/暂停", Click: func(*mygo.MenuItem, *mygo.Window) {
					TrayCmd.Emit(win, "toggle")
				}},
				updater.MenuItem(),
				{ID: "sep", Type: mygo.MenuItemSeparator},
				{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) {
					quitting = true
					win.Close()
				}},
			}),
		}); err != nil {
			log.Printf("tray: %v", err)
		} else {
			// double-click toggles the main window (menu stays on right-click)
			var lastClick time.Time
			tray.OnClick(func() {
				if time.Since(lastClick) < 400*time.Millisecond {
					lastClick = time.Time{}
					if win.IsVisible() {
						win.Hide()
					} else {
						win.Show()
					}
				} else {
					lastClick = time.Now()
				}
			})
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
