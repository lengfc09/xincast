package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

const sampleEpisode = `{
  "data": [{
    "id": "1000600000001",
    "type": "podcast-episodes",
    "attributes": {
      "name": "测试单集",
      "artistName": "测试节目",
      "url": "https://podcasts.apple.com/cn/podcast/id1000600000000?i=1000600000001",
      "assetUrl": "https://audio.example.com/ep1.m4a",
      "durationInMilliseconds": 3600000,
      "description": {"standard": "长描述", "short": "短描述"},
      "artwork": {"url": "https://img.example.com/{w}x{h}{c}.{f}"}
    },
    "relationships": {
      "podcasts": {"data": [{"id": "1000600000000", "type": "podcasts"}]}
    }
  }]
}`

const samplePositions = `{
  "data": [{
    "id": "1000600000001",
    "type": "playback-positions",
    "attributes": {
      "positionInMilliseconds": 125000,
      "completed": false,
      "recordedAtTimestamp": "2026-11-27T10:00:00Z"
    }
  }]
}`

func TestDecodeEpisode(t *testing.T) {
	items := flatten(decodeItems(json.RawMessage(sampleEpisode)))
	if len(items) != 1 {
		t.Fatalf("want 1 item, got %d", len(items))
	}
	it := items[0]
	if it.Title != "测试单集" || it.Audio != "https://audio.example.com/ep1.m4a" {
		t.Errorf("bad item: %+v", it)
	}
	if it.ShowID != "1000600000000" {
		t.Errorf("show id should come from relationships, got %q", it.ShowID)
	}
	if it.Artwork != "https://img.example.com/600x600bb.jpg" {
		t.Errorf("artwork template not expanded: %q", it.Artwork)
	}
	if it.Duration != 3600000 {
		t.Errorf("duration: %d", it.Duration)
	}
}

func TestDecodeEpisodeShowIDFromURL(t *testing.T) {
	s := `{"data":[{"id":"2","type":"podcast-episodes","attributes":{"name":"x","url":"https://podcasts.apple.com/cn/podcast/id555","description":{}}}]}`
	items := flatten(decodeItems(json.RawMessage(s)))
	if items[0].ShowID != "555" {
		t.Errorf("want show id 555 from url, got %q", items[0].ShowID)
	}
}

func TestPlaybackPositionParsing(t *testing.T) {
	a := NewAppleAPI(func() string { return "" })
	_ = a
	var wrap struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				PositionInMilliseconds int64  `json:"positionInMilliseconds"`
				Completed              bool   `json:"completed"`
				RecordedAtTimestamp    string `json:"recordedAtTimestamp"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(samplePositions), &wrap); err != nil || len(wrap.Data) != 1 {
		t.Fatalf("parse failed: %v", err)
	}
	if wrap.Data[0].Attributes.PositionInMilliseconds != 125000 {
		t.Errorf("position: %d", wrap.Data[0].Attributes.PositionInMilliseconds)
	}
}

func TestJWTExpiry(t *testing.T) {
	// header.payload.signature with exp=2000000000 (2033)
	tok := "eyJhbGciOiJIUzI1NiJ9.eyJleHAiOjIwMDAwMDAwMDB9.sig"
	if exp := jwtExpiry(tok); exp != 2000000000 {
		t.Errorf("exp: %d", exp)
	}
	if jwtExpiry("garbage") != 0 {
		t.Error("garbage should give 0")
	}
}

func TestSetCursorsKeepsPending(t *testing.T) {
	a := NewAppleAPI(func() string { return "" })
	a.setCursors([]string{"https://amp-api.podcasts.apple.com/v1/a?x=1", "https://amp-api.podcasts.apple.com/v1/b?x=2", "", "https://amp-api.podcasts.apple.com/v1/a?x=1"})
	if a.nextPage == "" || len(a.pendingPages) != 1 {
		t.Errorf("next=%q pending=%v", a.nextPage, a.pendingPages)
	}
	a.setCursors(nil)
	if a.nextPage != "" {
		t.Error("cursors should clear")
	}
}

func TestHostGuard(t *testing.T) {
	a := NewAppleAPI(func() string { return "" })
	if _, err := a.http(context.Background(), "https://evil.example.com/x", "GET", false, nil); err == nil {
		t.Error("non-apple host must be rejected")
	}
	if _, err := a.request(context.Background(), "relative", false, "GET", nil); err == nil {
		t.Error("bad path must be rejected")
	}
}

// TestLiveSmoke hits the real API. Run with: LIVE=1 go test -run Live -v
func TestLiveSmoke(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE=1 to run")
	}
	a := NewAppleAPI(func() string { return "" })
	ctx := context.Background()
	sections, failures, err := a.Home(ctx, false)
	if err != nil {
		t.Fatalf("home: %v", err)
	}
	if len(sections) == 0 {
		t.Fatalf("no sections, failures=%v", failures)
	}
	total := 0
	for _, s := range sections {
		total += len(s.Items)
	}
	t.Logf("home: %d sections, %d items, failures=%v", len(sections), total, failures)
	if total == 0 {
		t.Fatal("no items at all")
	}
	res, err := a.Search(ctx, "故事")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	t.Logf("search hits: %d", len(res))
	if len(res) == 0 {
		t.Fatal("search returned nothing")
	}
}
