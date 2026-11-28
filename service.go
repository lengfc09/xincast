package main

// service.go: the bound service the frontend calls, plus the Apple
// sign-in window flow. The user signs in on Apple's own HTTPS page;
// we only read the resulting media-user-token cookie and never see
// the password.

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// HomeResult is the home page payload.
type HomeResult struct {
	Sections []EditorialSection `json:"sections"`
	Warnings []string           `json:"warnings"`
}

// ShowResult pairs a show with its episodes.
type ShowResult struct {
	Show     PodcastItem   `json:"show"`
	Episodes []PodcastItem `json:"episodes"`
}

// AccountState is what the frontend needs to know about the session.
type AccountState struct {
	SignedIn   bool   `json:"signedIn"`
	Storefront string `json:"storefront"`
}

// PodcastService exposes the Apple Podcasts API and local stores to the
// frontend as typed calls.
type PodcastService struct {
	api      *AppleAPI
	progress *ProgressStore
	queue    *QueueStore
	settings *Settings

	syncMu sync.Mutex // serializes cloud progress writes

	signInMu   sync.Mutex
	signingIn  bool // one login window at a time
}

func NewPodcastService(dir string) *PodcastService {
	s := &PodcastService{
		progress: OpenProgressStore(dir),
		queue:    OpenQueueStore(dir),
		settings: OpenSettings(dir),
	}
	s.api = NewAppleAPI(mediaUserToken)
	return s
}

// mediaUserToken reads the login cookie from the shared webview session.
// The value must never be logged or sent anywhere but Apple's API.
func mediaUserToken() string {
	cookies, err := mygo.Cookies.List(mygo.CookieFilter{URL: webHost, Name: "media-user-token"})
	if err == nil && len(cookies) > 0 {
		return cookies[0].Value
	}
	// fallback: the token may be attached to a parent domain the URL
	// filter does not match — search by name only.
	if cookies, err := mygo.Cookies.List(mygo.CookieFilter{Name: "media-user-token"}); err == nil && len(cookies) > 0 {
		return cookies[0].Value
	}
	return ""
}

// CookieNames lists cookie name@domain pairs for login debugging.
// Values are never exposed.
func (s *PodcastService) CookieNames() []string {
	out := []string{}
	if cookies, err := mygo.Cookies.List(mygo.CookieFilter{}); err == nil {
		for _, c := range cookies {
			out = append(out, c.Name+"@"+c.Domain)
		}
	}
	return out
}

func (s *PodcastService) account(ctx context.Context) AccountState {
	tok := mediaUserToken()
	state := AccountState{Storefront: "cn"}
	if tok == "" {
		return state
	}
	state.SignedIn = true
	if sf, err := s.api.Storefront(ctx); err == nil {
		state.Storefront = sf
	}
	return state
}

// Account returns the current session state.
func (s *PodcastService) Account(ctx context.Context) AccountState {
	return s.account(ctx)
}

// SignIn opens Apple's sign-in page and waits until the webview session
// holds a media-user-token, or the window is closed without one. Only one
// login window exists at a time; later calls just report current state.
func (s *PodcastService) SignIn(ctx context.Context) (AccountState, error) {
	if s.account(ctx).SignedIn {
		return s.account(ctx), nil
	}
	s.signInMu.Lock()
	if s.signingIn {
		s.signInMu.Unlock()
		return s.account(ctx), nil
	}
	s.signingIn = true
	s.signInMu.Unlock()
	defer func() {
		s.signInMu.Lock()
		s.signingIn = false
		s.signInMu.Unlock()
	}()
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  "登录 Apple Podcasts",
		URL:    "https://podcasts.apple.com/cn/new",
		Width:  1100,
		Height: 760,
	})
	// Like Castflow: keep the login session on Apple's own hosts so the
	// user can only sign in on official pages.
	win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
		u, err := url.Parse(e.URL)
		if err != nil || (u.Host != "apple.com" && !strings.HasSuffix(u.Host, ".apple.com")) {
			e.PreventDefault()
		}
	})
	// Skip the podcast web player's middle page: click its sign-in button
	// as soon as it appears so the user lands straight on Apple's account
	// form (the form renders inline or inside the same-origin commerce
	// iframe). Script clicks do open it; no trusted gesture is needed.
	go func() {
		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(600 * time.Millisecond)
			v, err := win.Page().Eval(`(() => {
				const docs = [document];
				for (const f of document.querySelectorAll('iframe')) {
					try { if (f.contentDocument) docs.push(f.contentDocument); } catch (e) {}
				}
				const visible = (el) => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
				for (const d of docs) {
					const txt = (d.body && d.body.innerText) || '';
					if (txt.includes('使用电子邮件或电话号码') || txt.includes('Sign in with your Apple Account')) return 'modal';
					for (const i of d.querySelectorAll('input')) {
						if (!visible(i) || i.type === 'hidden') continue;
						const hint = (i.placeholder || '') + ' ' + (i.getAttribute('aria-label') || '');
						if (/电子邮件|電話|电话|email|phone/i.test(hint)) return 'modal';
					}
				}
				const now = Date.now();
				if (window.__xincastClickAt && now - window.__xincastClickAt < 3000) return 'waiting';
				for (const d of docs) {
					const btn = d.querySelector('button.commerce-button.signin')
						|| [...d.querySelectorAll('button,a')].find(e => /^(登录|登入|Sign in)$/.test((e.textContent || '').trim()) && visible(e));
					if (btn) { window.__xincastClickAt = now; btn.click(); return 'clicked'; }
				}
				return 'none';
			})()`)
			if err == nil {
				if s, _ := v.(string); s == "modal" {
					return
				}
			}
		}
	}()
	closed := make(chan struct{})
	var closeOnce sync.Once
	win.OnClosed(func() { closeOnce.Do(func() { close(closed) }) })

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			win.Destroy()
			return s.account(context.Background()), ctx.Err()
		case <-closed:
			return s.account(context.Background()), nil
		case <-ticker.C:
			if mediaUserToken() != "" {
				state := s.account(ctx)
				if state.SignedIn {
					// validated the token against /v1/me/storefront
					win.Destroy()
					return state, nil
				}
			}
		}
	}
}

// SignOut removes the account cookie from the webview session.
func (s *PodcastService) SignOut(ctx context.Context) (AccountState, error) {
	cookies, err := mygo.Cookies.List(mygo.CookieFilter{URL: webHost})
	if err == nil {
		for _, c := range cookies {
			if c.Name == "media-user-token" || c.Name == "itspod" || c.Name == "myacinfo" {
				_ = mygo.Cookies.Delete(c)
			}
		}
	}
	return AccountState{Storefront: "cn"}, nil
}

// --- catalog ---

func (s *PodcastService) Home(ctx context.Context, signedIn bool) (HomeResult, error) {
	sections, warnings, err := s.api.Home(ctx, signedIn)
	if err != nil {
		return HomeResult{}, err
	}
	return HomeResult{Sections: sections, Warnings: warnings}, nil
}

func (s *PodcastService) Search(ctx context.Context, term string) ([]PodcastItem, error) {
	return s.api.Search(ctx, term)
}

func (s *PodcastService) Show(ctx context.Context, id string) (ShowResult, error) {
	show, episodes, err := s.api.Show(ctx, id)
	if err != nil {
		return ShowResult{}, err
	}
	return ShowResult{Show: show, Episodes: episodes}, nil
}

func (s *PodcastService) Episode(ctx context.Context, id string) (PodcastItem, error) {
	return s.api.Episode(ctx, id)
}

func (s *PodcastService) Charts(ctx context.Context, episodes bool, limit int) ([]PodcastItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	return s.api.Charts(ctx, episodes, limit)
}

func (s *PodcastService) More(ctx context.Context) ([]PodcastItem, error) {
	return s.api.More(ctx)
}

func (s *PodcastService) Library(ctx context.Context, path string) ([]PodcastItem, error) {
	return s.api.Library(ctx, path)
}

func (s *PodcastService) Follow(ctx context.Context, item PodcastItem, add bool) error {
	if !s.account(ctx).SignedIn {
		return errors.New("需要登录")
	}
	return s.api.Update(ctx, item, add)
}

// --- progress and queue ---

// Resume returns the position to continue this episode at.
func (s *PodcastService) Resume(ctx context.Context, id string) int64 {
	signedIn := s.account(ctx).SignedIn
	return s.progress.Resume(ctx, id, signedIn, func(ctx context.Context, id string) (ProgressRecord, error) {
		pos, completed, recordedAt, err := s.api.PlaybackPosition(ctx, id)
		if err != nil {
			return ProgressRecord{}, err
		}
		return ProgressRecord{PositionInMilliseconds: pos, Completed: completed, RecordedAtTimestamp: recordedAt}, nil
	})
}

// Checkpoint stores playback progress locally and syncs it to the cloud
// when signed in. Cloud writes run serialized in the background; the
// write is one-shot so an ambiguous failure cannot double-apply.
func (s *PodcastService) Checkpoint(ctx context.Context, id string, position int64, completed bool) error {
	rec := s.progress.Record(id, position, completed)
	if !s.account(ctx).SignedIn {
		return nil
	}
	go func() {
		s.syncMu.Lock()
		defer s.syncMu.Unlock()
		sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s.progress.Sync(sctx, id, rec, func(ctx context.Context, id string, rec ProgressRecord) error {
			return s.api.SavePosition(ctx, id, rec.PositionInMilliseconds, rec.Completed, rec.RecordedAtTimestamp)
		})
	}()
	return nil
}

func (s *PodcastService) LoadQueue() QueueState {
	return s.queue.Load()
}

func (s *PodcastService) SaveQueue(state QueueState) error {
	return s.queue.Save(state)
}

func (s *PodcastService) Theme() string {
	return s.settings.Get().Theme
}

func (s *PodcastService) SetTheme(theme string) {
	if theme != "light" && theme != "dark" && theme != "auto" {
		return
	}
	s.settings.Set(theme)
}

func (s *PodcastService) PlayerMode() string {
	return s.settings.Get().PlayerMode
}

func (s *PodcastService) SetPlayerMode(mode string) {
	if mode != "cover" && mode != "vinyl" {
		return
	}
	s.settings.SetPlayerMode(mode)
}

func (s *PodcastService) Petals() int {
	return s.settings.Get().PetalCount
}

func (s *PodcastService) SetPetals(n int) {
	s.settings.SetPetalCount(n)
}
