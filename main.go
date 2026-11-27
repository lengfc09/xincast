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
			Title:           "听见播客",
			Width:           1200,
			Height:          780,
			MinWidth:        860,
			MinHeight:       560,
			BackgroundColor: "#0f1115",
			StateKey:        "main",
			URL:             "/",
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
