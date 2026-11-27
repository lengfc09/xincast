package main

// api.go talks to the Apple Podcasts web API (amp-api.podcasts.apple.com),
// the same observed, undocumented endpoints the official web client uses.
// Ported from Castflow's Api.kt (MIT, lljszzc/Castflow).

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ampHost  = "https://amp-api.podcasts.apple.com"
	webHost  = "https://podcasts.apple.com"
	webLang  = "zh-CN"
	maxPages = 24
)

var (
	jwtRe      = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	scriptRe   = regexp.MustCompile(`<script[^>]+src="(/assets/index[^"]+\.js)"`)
	numericID  = regexp.MustCompile(`^\d+$`)
	appleIDRe  = regexp.MustCompile(`/id(\d+)`)
	ErrNotAuth = errors.New("登录会话不可用，请重新登录")
)

// PodcastItem is one show or episode, flattened for the frontend.
type PodcastItem struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Artwork     string `json:"artwork"`
	Audio       string `json:"audio,omitempty"`
	Description string `json:"description,omitempty"`
	Duration    int64  `json:"duration"`
	URL         string `json:"url,omitempty"`
	ShowID      string `json:"showId,omitempty"`
}

// EditorialSection is a titled row of items.
type EditorialSection struct {
	ID    string        `json:"id"`
	Title string        `json:"title"`
	Items []PodcastItem `json:"items"`
}

// BrowseCategory is a category tile from search-landing.
type BrowseCategory struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Artwork string `json:"artwork"`
	Route   string `json:"route"`
	Color   int64  `json:"color"`
}

// httpError carries a status code for retry decisions.
type httpError struct{ code int }

func (e *httpError) Error() string {
	if e.code == 403 {
		return ErrNotAuth.Error()
	}
	return fmt.Sprintf("请求失败（%d）", e.code)
}

// AppleAPI is the client. userToken returns the current media-user-token or "".
type AppleAPI struct {
	userToken func() string

	mu           sync.Mutex
	bearer       string
	storefront   string
	language     string
	checkedAt    time.Time
	checkedUser  string
	pendingPages []string
	nextPage     string
	client       *http.Client
}

func NewAppleAPI(userToken func() string) *AppleAPI {
	return &AppleAPI{
		userToken:  userToken,
		storefront: "cn",
		language:   webLang,
		client:     &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: systemProxy}},
	}
}

// systemProxy mirrors the OS proxy: environment first, then the Windows
// registry setting, so requests work on networks that need a proxy.
func systemProxy(req *http.Request) (*url.URL, error) {
	for _, key := range []string{strings.ToUpper(req.URL.Scheme) + "_PROXY", "ALL_PROXY"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			if u, err := url.Parse(v); err == nil {
				return u, nil
			}
		}
	}
	if runtime.GOOS == "windows" {
		if u := windowsSystemProxy(); u != nil {
			return u, nil
		}
	}
	return nil, nil
}

func windowsSystemProxy() *url.URL {
	out, err := exec.Command("reg", "query",
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`).Output()
	if err != nil {
		return nil
	}
	text := string(out)
	if !regexp.MustCompile(`ProxyEnable\s+REG_DWORD\s+0x1`).MatchString(text) {
		return nil
	}
	m := regexp.MustCompile(`ProxyServer\s+REG_SZ\s+(\S+)`).FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	addr := m[1]
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil {
		return nil
	}
	return u
}

// --- low-level HTTP ---

func (a *AppleAPI) http(ctx context.Context, rawURL, method string, account bool, body []byte) ([]byte, error) {
	if !strings.HasPrefix(rawURL, "https://") {
		return nil, errors.New("only https")
	}
	host := strings.TrimPrefix(strings.TrimPrefix(rawURL, "https://"), "/")
	if i := strings.IndexAny(host, "/?"); i >= 0 {
		host = host[:i]
	}
	if host != "amp-api.podcasts.apple.com" && host != "podcasts.apple.com" {
		return nil, errors.New("unexpected host: " + host)
	}
	var rd io.Reader
	if body != nil {
		rd = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return nil, err
	}
	if strings.Contains(rawURL, "amp-api.podcasts.apple.com") {
		a.mu.Lock()
		bearer := a.bearer
		a.mu.Unlock()
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Origin", webHost)
		if account {
			if tok := a.userToken(); tok != "" {
				req.Header.Set("media-user-token", tok)
			}
		}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &httpError{code: resp.StatusCode}
	}
	return data, nil
}

// ensureBearer discovers the public bearer token from the official web
// client's assets at runtime (never hardcoded), refreshing before expiry.
func (a *AppleAPI) ensureBearer(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.bearer != "" {
		if exp := jwtExpiry(a.bearer); exp == 0 || exp > time.Now().Unix()+60 {
			return nil
		}
	}
	html, err := a.http(ctx, webHost+"/cn/new", "GET", false, nil)
	if err != nil {
		return fmt.Errorf("暂时无法获取服务配置: %w", err)
	}
	m := scriptRe.FindSubmatch(html)
	if m == nil {
		return errors.New("暂时无法获取服务配置")
	}
	js, err := a.http(ctx, webHost+string(m[1]), "GET", false, nil)
	if err != nil {
		return fmt.Errorf("暂时无法获取服务配置: %w", err)
	}
	tok := jwtRe.Find(js)
	if tok == nil {
		return errors.New("暂时无法获取服务令牌")
	}
	a.bearer = string(tok)
	return nil
}

func jwtExpiry(token string) int64 {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return 0
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return 0
	}
	return claims.Exp
}

// request performs an amp-api request. Reads retry once on 401 with a fresh
// bearer; writes never retry (a duplicate mutation could double-apply).
func (a *AppleAPI) request(ctx context.Context, path string, account bool, method string, body []byte) (json.RawMessage, error) {
	if !strings.HasPrefix(path, "/v1/") {
		return nil, errors.New("bad path")
	}
	if err := a.ensureBearer(ctx); err != nil {
		return nil, err
	}
	data, err := a.http(ctx, ampHost+path, method, account, body)
	if he, ok := err.(*httpError); ok && he.code == 401 && method == "GET" {
		a.mu.Lock()
		a.bearer = ""
		a.mu.Unlock()
		if err2 := a.ensureBearer(ctx); err2 != nil {
			return nil, err2
		}
		data, err = a.http(ctx, ampHost+path, method, account, body)
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		data = []byte("{}")
	}
	return json.RawMessage(data), nil
}

// --- JSON:API helpers ---

type rawItem struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Attributes struct {
		Name        string            `json:"name"`
		ArtistName  string            `json:"artistName"`
		URL         string            `json:"url"`
		AssetURL    string            `json:"assetUrl"`
		DurationMs  int64             `json:"durationInMilliseconds"`
		Description map[string]string `json:"description"`
		Artwork     struct {
			URL string `json:"url"`
		} `json:"artwork"`
	} `json:"attributes"`
	Relationships map[string]struct {
		Data json.RawMessage `json:"data"`
	} `json:"relationships"`
}

func firstRelatedID(rels map[string]struct {
	Data json.RawMessage `json:"data"`
}, names ...string) string {
	for _, name := range names {
		r, ok := rels[name]
		if !ok {
			continue
		}
		var arr []struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(r.Data, &arr); err == nil && len(arr) > 0 {
			return arr[0].ID
		}
		var one struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(r.Data, &one); err == nil && one.ID != "" {
			return one.ID
		}
	}
	return ""
}

func artworkURL(u string, w, h int) string {
	r := strings.NewReplacer("{w}", strconv.Itoa(w), "{h}", strconv.Itoa(h), "{f}", "jpg", "{c}", "bb", "{b}", "none")
	return r.Replace(u)
}

func (r rawItem) item() PodcastItem {
	a := r.Attributes
	showID := firstRelatedID(r.Relationships, "podcasts", "podcast", "podcast")
	if showID == "" {
		showID = a.Description["podcastId"]
	}
	if showID == "" {
		if m := appleIDRe.FindStringSubmatch(a.URL); m != nil {
			showID = m[1]
		}
	}
	desc := a.Description["standard"]
	if desc == "" {
		desc = a.Description["short"]
	}
	return PodcastItem{
		ID: r.ID, Type: r.Type, Title: a.Name, Author: a.ArtistName,
		Artwork: artworkURL(a.Artwork.URL, 600, 600), Audio: a.AssetURL,
		Description: desc, Duration: a.DurationMs, URL: a.URL, ShowID: showID,
	}
}

func decodeItems(data json.RawMessage) []rawItem {
	var wrap struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &wrap); err == nil && wrap.Data != nil {
		data = wrap.Data
	}
	var items []rawItem
	if err := json.Unmarshal(data, &items); err == nil {
		return items
	}
	var one rawItem
	if err := json.Unmarshal(data, &one); err == nil && one.ID != "" {
		return []rawItem{one}
	}
	return nil
}

func flatten(items []rawItem) []PodcastItem {
	out := make([]PodcastItem, 0, len(items))
	for _, it := range items {
		out = append(out, it.item())
	}
	return out
}

// resultsPage handles both plain data pages and results-blocked payloads.
func (a *AppleAPI) resultsPage(payload json.RawMessage) []PodcastItem {
	var wrap struct {
		Results map[string]json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(payload, &wrap); err != nil || wrap.Results == nil {
		return flatten(decodeItems(payload))
	}
	var out []PodcastItem
	var cursors []string
	for _, block := range wrap.Results {
		out = append(out, a.resultBlock(block, &cursors)...)
	}
	a.setCursors(cursors)
	return out
}

func (a *AppleAPI) resultBlock(block json.RawMessage, cursors *[]string) []PodcastItem {
	tryBlocks := func(data json.RawMessage) {
		var b struct {
			Next string          `json:"next"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(data, &b) == nil && b.Next != "" {
			*cursors = append(*cursors, b.Next)
		}
	}
	var arr []json.RawMessage
	if json.Unmarshal(block, &arr) == nil {
		var out []PodcastItem
		for _, el := range arr {
			tryBlocks(el)
			out = append(out, flatten(decodeItems(el))...)
		}
		return out
	}
	tryBlocks(block)
	return flatten(decodeItems(block))
}

// setCursors keeps every pending next link; pagination may expose several.
func (a *AppleAPI) setCursors(paths []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	seen := map[string]bool{}
	var all []string
	for _, p := range append([]string{}, paths...) {
		if p != "" && !seen[p] {
			seen[p] = true
			all = append(all, p)
		}
	}
	a.nextPage = ""
	if len(all) > 0 {
		a.nextPage = all[0]
		a.pendingPages = all[1:]
	} else {
		a.pendingPages = nil
	}
}

// More follows the next-page cursor of the last query.
func (a *AppleAPI) More(ctx context.Context) ([]PodcastItem, error) {
	a.mu.Lock()
	next := a.nextPage
	a.mu.Unlock()
	if next == "" {
		return nil, nil
	}
	u, err := url.Parse(next)
	if err != nil || (u.Host != "" && u.Host != "amp-api.podcasts.apple.com") {
		return nil, errors.New("bad cursor")
	}
	if !strings.HasPrefix(u.Path, "/v1/") {
		return nil, errors.New("bad cursor path")
	}
	path := u.Path
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	payload, err := a.request(ctx, path, strings.HasPrefix(u.Path, "/v1/me/"), "GET", nil)
	if err != nil {
		return nil, err
	}
	return a.resultsPage(payload), nil
}

// --- endpoints ---

// Storefront resolves the account's storefront; falls back to cn.
func (a *AppleAPI) Storefront(ctx context.Context) (string, error) {
	tok := a.userToken()
	a.mu.Lock()
	if tok != "" && tok == a.checkedUser && time.Since(a.checkedAt) < 2*time.Minute {
		sf := a.storefront
		a.mu.Unlock()
		return sf, nil
	}
	a.mu.Unlock()
	if tok == "" {
		return "cn", nil
	}
	payload, err := a.request(ctx, "/v1/me/storefront", true, "GET", nil)
	if err != nil {
		return "", err
	}
	sf := "cn"
	for _, it := range decodeItems(payload) {
		if regexp.MustCompile(`^[a-z]{2}$`).MatchString(it.ID) {
			sf = it.ID
		}
	}
	a.mu.Lock()
	a.storefront, a.checkedUser, a.checkedAt = sf, tok, time.Now()
	a.mu.Unlock()
	return sf, nil
}

func (a *AppleAPI) currentStorefront() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.storefront
}

// Home builds the home page: signed-in shelves, popular chart, editorial.
func (a *AppleAPI) Home(ctx context.Context, signedIn bool) ([]EditorialSection, []string, error) {
	var mu sync.Mutex
	var sections []EditorialSection
	var failures []string
	var wg sync.WaitGroup
	run := func(title string, f func() ([]PodcastItem, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := f()
			mu.Lock()
			defer mu.Unlock()
			if err != nil || len(items) == 0 {
				if err != nil {
					failures = append(failures, title)
				}
				return
			}
			sections = append(sections, EditorialSection{ID: title, Title: title, Items: items})
		}()
	}
	if signedIn {
		for _, p := range []struct{ title, path string }{
			{"新单集", "library/new-episodes"},
			{"继续播放", "continue-playing/podcast-episodes"},
			{"最近播放", "recent/played/podcast-episodes"},
		} {
			run(p.title, func() ([]PodcastItem, error) {
				payload, err := a.request(ctx, "/v1/me/"+p.path+"?limit=12", true, "GET", nil)
				if err != nil {
					return nil, err
				}
				return flatten(decodeItems(payload)), nil
			})
		}
	}
	run("热门节目", func() ([]PodcastItem, error) {
		payload, err := a.request(ctx, "/v1/catalog/"+a.currentStorefront()+"/charts?chart=top&genre=26&types=podcasts&limit=12", false, "GET", nil)
		if err != nil {
			return nil, err
		}
		return a.resultsPage(payload), nil
	})
	wg.Wait()
	editorial, err := a.Editorial(ctx)
	if err != nil {
		failures = append(failures, "编辑精选")
	}
	sections = append(sections, editorial...)
	a.mu.Lock()
	a.nextPage, a.pendingPages = "", nil
	a.mu.Unlock()
	return sections, failures, nil
}

// Editorial walks the podcasts grouping for curated shelves.
func (a *AppleAPI) Editorial(ctx context.Context) ([]EditorialSection, error) {
	payload, err := a.request(ctx, "/v1/editorial/"+a.currentStorefront()+"/groupings?platform=web&name=podcasts&include%5Bgroupings%5D=category&l="+url.QueryEscape(a.language), false, "GET", nil)
	if err != nil {
		return nil, err
	}
	sections := map[string]EditorialSection{}
	found := map[string]PodcastItem{}
	order := []string{}
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			if t["type"] == "podcasts" {
				if raw := marshalRaw(t); raw != nil {
					it := raw.item()
					if _, ok := found[it.ID]; !ok && it.Title != "" {
						found[it.ID] = it
					}
				}
			}
			title := ""
			if attrs, ok := t["attributes"].(map[string]any); ok {
				title, _ = attrs["name"].(string)
			}
			if title != "" {
				if rels, ok := t["relationships"].(map[string]any); ok {
					if contents, ok := rels["contents"].(map[string]any); ok {
						if data, ok := contents["data"].([]any); ok && len(data) > 0 {
							var items []PodcastItem
							for _, d := range data {
								if raw := marshalRaw(d); raw != nil {
									it := raw.item()
									if it.Title != "" && (it.Type == "podcasts" || it.Type == "podcast-episodes") {
										items = append(items, it)
									}
								}
							}
							if len(items) > 0 {
								id, _ := t["id"].(string)
								if _, ok := sections[id]; !ok {
									order = append(order, id)
								}
								sections[id] = EditorialSection{ID: id, Title: title, Items: items}
							}
						}
					}
				}
			}
			for _, v := range t {
				walk(v)
			}
		case []any:
			for _, v := range t {
				walk(v)
			}
		}
	}
	var root any
	if err := json.Unmarshal(payload, &root); err != nil {
		return nil, err
	}
	walk(root)
	out := make([]EditorialSection, 0, len(order))
	for _, id := range order {
		out = append(out, sections[id])
	}
	if len(out) == 0 && len(found) > 0 {
		items := make([]PodcastItem, 0, len(found))
		for _, it := range found {
			items = append(items, it)
		}
		out = append(out, EditorialSection{ID: "editorial", Title: "编辑精选", Items: items})
	}
	return out, nil
}

func marshalRaw(v any) *rawItem {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var r rawItem
	if json.Unmarshal(b, &r) != nil || r.ID == "" {
		return nil
	}
	return &r
}

// Charts returns a chart list.
func (a *AppleAPI) Charts(ctx context.Context, episodes bool, limit int) ([]PodcastItem, error) {
	typ := "podcasts"
	if episodes {
		typ = "podcast-episodes"
	}
	payload, err := a.request(ctx, "/v1/catalog/"+a.currentStorefront()+"/charts?chart=top&genre=26&types="+typ+"&limit="+strconv.Itoa(limit), false, "GET", nil)
	if err != nil {
		return nil, err
	}
	return a.resultsPage(payload), nil
}

// Search finds shows and episodes.
func (a *AppleAPI) Search(ctx context.Context, term string) ([]PodcastItem, error) {
	payload, err := a.request(ctx, "/v1/catalog/"+a.currentStorefront()+"/search?term="+url.QueryEscape(term)+"&types=podcasts,podcast-episodes&limit=25", false, "GET", nil)
	if err != nil {
		return nil, err
	}
	return a.resultsPage(payload), nil
}

// Show lists a show and its episodes.
func (a *AppleAPI) Show(ctx context.Context, id string) (PodcastItem, []PodcastItem, error) {
	if !numericID.MatchString(id) {
		return PodcastItem{}, nil, errors.New("bad id")
	}
	payload, err := a.request(ctx, "/v1/catalog/"+a.currentStorefront()+"/podcasts/"+id+"?include=episodes", false, "GET", nil)
	if err != nil {
		return PodcastItem{}, nil, err
	}
	items := decodeItems(payload)
	var show PodcastItem
	if len(items) > 0 {
		show = items[0].item()
	}
	// episodes come via the relationship
	var eps []PodcastItem
	var root struct {
		Data []struct {
			Relationships map[string]struct {
				Data json.RawMessage `json:"data"`
			} `json:"relationships"`
		} `json:"data"`
	}
	if json.Unmarshal(payload, &root) == nil && len(root.Data) > 0 {
		if rel, ok := root.Data[0].Relationships["episodes"]; ok {
			eps = flatten(decodeItems(rel.Data))
		}
	}
	return show, eps, nil
}

// Episode fetches one episode.
func (a *AppleAPI) Episode(ctx context.Context, id string) (PodcastItem, error) {
	if !numericID.MatchString(id) {
		return PodcastItem{}, errors.New("bad id")
	}
	payload, err := a.request(ctx, "/v1/catalog/"+a.currentStorefront()+"/podcast-episodes/"+id, false, "GET", nil)
	if err != nil {
		return PodcastItem{}, err
	}
	items := decodeItems(payload)
	if len(items) == 0 {
		return PodcastItem{}, errors.New("not found")
	}
	return items[0].item(), nil
}

// Library lists a signed-in shelf (library/podcasts, library/podcast-episodes,
// new-episodes, continue-playing/podcast-episodes, ...).
func (a *AppleAPI) Library(ctx context.Context, path string) ([]PodcastItem, error) {
	if !regexp.MustCompile(`^[a-z-]+(/[a-z-]+)?$`).MatchString(path) {
		return nil, errors.New("bad path")
	}
	payload, err := a.request(ctx, "/v1/me/"+path+"?limit=30", true, "GET", nil)
	if err != nil {
		return nil, err
	}
	return flatten(decodeItems(payload)), nil
}

// Update follows/unfollows or saves/unsaves.
func (a *AppleAPI) Update(ctx context.Context, item PodcastItem, add bool) error {
	if !numericID.MatchString(item.ID) {
		return errors.New("bad id")
	}
	kind := "podcast-episodes"
	if item.Type == "podcasts" {
		kind = "podcasts"
	}
	method := "DELETE"
	if add {
		method = "POST"
	}
	_, err := a.request(ctx, "/v1/me/library/"+kind+"/"+item.ID, true, method, nil)
	return err
}

// PlaybackPosition reads the cloud progress of one episode.
func (a *AppleAPI) PlaybackPosition(ctx context.Context, id string) (position int64, completed bool, recordedAt string, err error) {
	if !numericID.MatchString(id) {
		return 0, false, "", errors.New("bad id")
	}
	payload, err := a.request(ctx, "/v1/me/playback/positions/podcast-episodes?ids="+id, true, "GET", nil)
	if err != nil {
		return 0, false, "", err
	}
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
	if err := json.Unmarshal(payload, &wrap); err != nil {
		return 0, false, "", err
	}
	for _, it := range wrap.Data {
		if it.ID == id {
			return it.Attributes.PositionInMilliseconds, it.Attributes.Completed, it.Attributes.RecordedAtTimestamp, nil
		}
	}
	return 0, false, "", nil
}

// SavePosition writes progress to the cloud.
func (a *AppleAPI) SavePosition(ctx context.Context, id string, position int64, completed bool, recordedAt string) error {
	if !numericID.MatchString(id) {
		return errors.New("bad id")
	}
	body, _ := json.Marshal(map[string]any{
		"type":       "playback-positions",
		"attributes": map[string]any{"positionInMilliseconds": position, "completed": completed, "recordedAtTimestamp": recordedAt},
	})
	_, err := a.request(ctx, "/v1/me/playback/positions/podcast-episodes/"+id, true, "PUT", body)
	return err
}
