package main

// progress.go: local playback progress with serialized cloud sync,
// queue persistence and small settings. Pattern follows Castflow's
// ProgressStore.kt: local record wins nothing blindly — the newer
// record (local vs cloud) by recordedAtTimestamp decides.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ProgressRecord is one episode's playback state.
type ProgressRecord struct {
	PositionInMilliseconds int64  `json:"positionInMilliseconds"`
	Completed              bool   `json:"completed"`
	RecordedAtTimestamp    string `json:"recordedAtTimestamp"`
	Pending                bool   `json:"pending,omitempty"`
}

// ProgressStore keeps records in one JSON file under user data.
type ProgressStore struct {
	mu   sync.Mutex
	path string
	recs map[string]ProgressRecord
}

func OpenProgressStore(dir string) *ProgressStore {
	p := &ProgressStore{path: filepath.Join(dir, "progress.json"), recs: map[string]ProgressRecord{}}
	if data, err := os.ReadFile(p.path); err == nil {
		_ = json.Unmarshal(data, &p.recs)
	}
	return p
}

func (p *ProgressStore) saveLocked() {
	data, err := json.Marshal(p.recs)
	if err != nil {
		return
	}
	tmp := p.path + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, p.path)
	}
}

// Record stores a checkpoint locally and returns the record to sync.
func (p *ProgressStore) Record(id string, position int64, completed bool) ProgressRecord {
	rec := ProgressRecord{
		PositionInMilliseconds: max(position, 0),
		Completed:              completed,
		RecordedAtTimestamp:    time.Now().UTC().Format(time.RFC3339),
		Pending:                true,
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recs[id] = rec
	p.saveLocked()
	return rec
}

// Resume returns the position to continue at: the newer of local and
// cloud records; completed episodes restart at zero.
func (p *ProgressStore) Resume(ctx context.Context, id string, signedIn bool, cloud func(context.Context, string) (ProgressRecord, error)) int64 {
	var remote *ProgressRecord
	if signedIn && cloud != nil {
		if rec, err := cloud(ctx, id); err == nil && rec.RecordedAtTimestamp != "" {
			remote = &rec
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	local := p.recs[id]
	best := newerProgress(&local, remote, local.RecordedAtTimestamp != "")
	if best == remote && remote != nil {
		p.recs[id] = *remote
		p.saveLocked()
	}
	return resumePosition(best)
}

func newerProgress(local, remote *ProgressRecord, hasLocal bool) *ProgressRecord {
	parse := func(r *ProgressRecord) time.Time {
		if r == nil {
			return time.Time{}
		}
		t, err := time.Parse(time.RFC3339, r.RecordedAtTimestamp)
		if err != nil {
			return time.Time{}
		}
		return t
	}
	if remote != nil && (parse(remote).After(parse(local)) || (parse(remote).Equal(parse(local)) && !hasLocal)) {
		return remote
	}
	if hasLocal {
		return local
	}
	return remote
}

func resumePosition(rec *ProgressRecord) int64 {
	if rec == nil {
		return 0
	}
	if rec.Completed {
		return 0
	}
	if rec.PositionInMilliseconds < 0 {
		return 0
	}
	return rec.PositionInMilliseconds
}

// Sync PUTs a local checkpoint to the cloud. Only reads may be retried by
// callers; this write is one-shot so an ambiguous failure cannot double-apply.
func (p *ProgressStore) Sync(ctx context.Context, id string, rec ProgressRecord, save func(context.Context, string, ProgressRecord) error) {
	if err := save(ctx, id, rec); err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if cur, ok := p.recs[id]; ok && cur.RecordedAtTimestamp == rec.RecordedAtTimestamp {
		cur.Pending = false
		p.recs[id] = cur
		p.saveLocked()
	}
}

// QueueState is the persisted playback queue.
type QueueState struct {
	Items    []PodcastItem `json:"items"`
	Index    int           `json:"index"`
	Position int64         `json:"position"`
	Rate     float64       `json:"rate"`
}

// QueueStore persists the queue across restarts.
type QueueStore struct {
	mu   sync.Mutex
	path string
}

func OpenQueueStore(dir string) *QueueStore {
	return &QueueStore{path: filepath.Join(dir, "queue.json")}
}

func (q *QueueStore) Load() QueueState {
	q.mu.Lock()
	defer q.mu.Unlock()
	state := QueueState{Rate: 1}
	data, err := os.ReadFile(q.path)
	if err != nil {
		return state
	}
	_ = json.Unmarshal(data, &state)
	if state.Rate <= 0 {
		state.Rate = 1
	}
	return state
}

func (q *QueueStore) Save(state QueueState) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if state.Rate <= 0 {
		state.Rate = 1
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tmp := q.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, q.path)
}

// Settings holds the small prefs (theme, player mode, petals).
type Settings struct {
	mu         sync.Mutex
	path       string
	Theme      string `json:"theme"`
	PlayerMode string `json:"playerMode"`
	PetalCount int    `json:"petalCount"`
}

func OpenSettings(dir string) *Settings {
	s := &Settings{path: filepath.Join(dir, "settings.json"), Theme: "auto", PlayerMode: "cover", PetalCount: 5}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	if s.PlayerMode != "vinyl" {
		s.PlayerMode = "cover"
	}
	s.PetalCount = max(0, min(24, s.PetalCount))
	return s
}

func (s *Settings) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Settings{Theme: s.Theme, PlayerMode: s.PlayerMode, PetalCount: s.PetalCount}
}

func (s *Settings) saveLocked() {
	data, err := json.Marshal(s)
	if err == nil {
		tmp := s.path + ".tmp"
		if os.WriteFile(tmp, data, 0o600) == nil {
			_ = os.Rename(tmp, s.path)
		}
	}
}

func (s *Settings) Set(theme string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Theme = theme
	s.saveLocked()
}

func (s *Settings) SetPlayerMode(mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.PlayerMode = mode
	s.saveLocked()
}

func (s *Settings) SetPetalCount(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.PetalCount = max(0, min(24, n))
	s.saveLocked()
}
