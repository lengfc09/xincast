package main

// main.go: window + bindings for 听见播客 (Windows Apple Podcasts client).

import (
	"log"

	"github.com/egoist/mygo"
)

func main() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	service := NewPodcastService(dir)
	mygo.Bind(service)

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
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
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
