package main

// main.go: window + tray + bindings for 馨Cast (Windows Apple Podcasts client).

import (
	_ "embed"
	"log"

	"github.com/egoist/mygo"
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

	quitting := false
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
		if _, err := mygo.NewTray(mygo.TrayOptions{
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
				{ID: "sep", Type: mygo.MenuItemSeparator},
				{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) {
					quitting = true
					win.Close()
				}},
			}),
		}); err != nil {
			log.Printf("tray: %v", err)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
