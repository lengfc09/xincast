package main

// nowplaying_bridge.go: system media integration for the platforms where
// the webview does not wire navigator.mediaSession to the OS. Windows is
// left alone: WebView2 forwards Media Session to SMTC itself, and this
// bridge stays silent there so the two never fight over one set of
// controls. On macOS (WKWebView) the page mirrors playback state through
// these bindings, mygo.NowPlaying drives MPNowPlayingInfoCenter, and the
// hardware media keys and the system's media controls come back through
// the Media event.

import (
	"context"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Media sends media key commands to the page: "play", "pause", "stop",
// "next", "previous", or "seek:<seconds>".
var Media = mygo.NewEvent[string]("media")

// mediaBridgeEnabled reports whether the Go-side Now Playing bridge
// drives the system's media surfaces (everything but Windows).
func mediaBridgeEnabled() bool { return runtime.GOOS != "windows" }

// npLast is the info Set last, so state updates can carry the rate along.
var (
	npMu   sync.Mutex
	npLast mygo.NowPlayingInfo
)

// artworkCache memoizes downloaded cover art for NowPlayingInfo.Artwork.
var artworkCache sync.Map // artwork URL -> []byte

func fetchArtwork(rawURL string) []byte {
	if rawURL == "" {
		return nil
	}
	if v, ok := artworkCache.Load(rawURL); ok {
		return v.([]byte)
	}
	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{Proxy: systemProxy},
	}
	resp, err := client.Get(rawURL)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil
	}
	artworkCache.Store(rawURL, data)
	return data
}

// NowPlayingTrack shows the playing track where the system shows media
// (Now Playing on macOS). A no-op on Windows, where the webview's own
// Media Session integration already shows it.
func (s *PodcastService) NowPlayingTrack(ctx context.Context, title, artist, artworkURL string, durationSec float64) error {
	if !mediaBridgeEnabled() {
		return nil
	}
	artwork := fetchArtwork(artworkURL)
	npMu.Lock()
	npLast = mygo.NowPlayingInfo{
		Title:    title,
		Artist:   artist,
		Artwork:  artwork,
		Duration: time.Duration(durationSec * float64(time.Second)),
		Rate:     1,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaStop | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	}
	info := npLast
	npMu.Unlock()
	mygo.NowPlaying.Set(info)
	return nil
}

// NowPlayingState reports what playback is doing: state is "playing",
// "paused" or "stopped", position is in seconds, rate is the playback
// speed (1 is normal). A no-op on Windows.
func (s *PodcastService) NowPlayingState(ctx context.Context, state string, positionSec, rate float64) error {
	if !mediaBridgeEnabled() {
		return nil
	}
	ps := mygo.PlaybackPlaying
	switch state {
	case "paused":
		ps = mygo.PlaybackPaused
	case "stopped":
		ps = mygo.PlaybackStopped
	}
	pos := time.Duration(positionSec * float64(time.Second))
	npMu.Lock()
	rateChanged := rate > 0 && rate != npLast.Rate && npLast.Title != ""
	npLast.State = ps
	npLast.Position = pos
	if rate > 0 {
		npLast.Rate = rate
	}
	info := npLast
	npMu.Unlock()
	if rateChanged {
		// The rate lives in the info, not in SetPlayback.
		mygo.NowPlaying.Set(info)
	}
	mygo.NowPlaying.SetPlayback(ps, pos)
	return nil
}

// NowPlayingClear removes the track from where the system shows media.
// A no-op on Windows.
func (s *PodcastService) NowPlayingClear(ctx context.Context) {
	if !mediaBridgeEnabled() {
		return
	}
	npMu.Lock()
	npLast = mygo.NowPlayingInfo{}
	npMu.Unlock()
	mygo.NowPlaying.Clear()
}

// setupMediaBridge routes the media keys and the system's media controls
// to the page. Skipped on Windows: SMTC reaches the webview's Media
// Session handlers directly.
func setupMediaBridge() {
	if !mediaBridgeEnabled() {
		return
	}
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		var msg string
		switch cmd {
		case mygo.MediaPlay:
			msg = "play"
		case mygo.MediaPause:
			msg = "pause"
		case mygo.MediaStop:
			msg = "stop"
		case mygo.MediaNext:
			msg = "next"
		case mygo.MediaPrevious:
			msg = "previous"
		case mygo.MediaSeek:
			msg = "seek:" + strconv.FormatFloat(pos.Seconds(), 'f', 3, 64)
		default:
			return
		}
		_ = Media.Broadcast(msg)
	})
}
