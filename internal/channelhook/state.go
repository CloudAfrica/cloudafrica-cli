package channelhook

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
)

const (
	maxRefs  = 10 // the server's cap for a session
	maxShown = 500
)

// state is one Claude session's cache. It holds no secret and no post content.
type state struct {
	Profile    string    `json:"profile"`
	AccountID  string    `json:"accountId"`
	Started    time.Time `json:"started"`
	Registered bool      `json:"registered,omitempty"`
	Ended      bool      `json:"ended,omitempty"`
	Top        string    `json:"top,omitempty"` // the checkout last edited
	Refs       []string  `json:"refs,omitempty"`
	Shown      []string  `json:"shown,omitempty"`
	ShownWho   []string  `json:"shownWho,omitempty"`
	LastInbox  time.Time `json:"lastInbox,omitzero"`
	LastFeed   time.Time `json:"lastFeed,omitzero"`
	LastScan   time.Time `json:"lastScan,omitzero"`
	Delivered  int       `json:"delivered,omitempty"` // lines shown, against the session's cap
	WakeOff    time.Time `json:"wakeOff,omitzero"`
}

// addRef puts ref first; the oldest fall off.
func (s *state) addRef(ref string) {
	s.Refs = slices.Insert(slices.DeleteFunc(s.Refs, func(r string) bool { return r == ref }), 0, ref)
	s.Refs = s.Refs[:min(len(s.Refs), maxRefs)]
}

func appendCapped(ids []string, id string) []string {
	ids = append(ids, id)
	return ids[max(0, len(ids)-maxShown):]
}

// update reads the session's state, applies fn and writes it back, under the session's lock. fn must not
// touch the network. It returns the state as written.
func update(ctx context.Context, dir string, fn func(s *state)) (state, error) {
	var s state
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return s, err
	}
	release, err := lockWithin(ctx, filepath.Join(dir, "state.lock"))
	if err != nil {
		return s, err
	}
	defer release()
	path := filepath.Join(dir, "state.json")
	if data, err := os.ReadFile(path); err == nil {
		// A damaged cache starts over rather than failing every later hook.
		if json.Unmarshal(data, &s) != nil {
			s = state{}
		}
	}
	fn(&s)
	data, err := json.Marshal(s)
	if err != nil {
		return s, err
	}
	return s, writeAtomic(path, data)
}

func lockWithin(ctx context.Context, path string) (func(), error) {
	for {
		release, ok, err := profile.TryLockFile(path)
		if err != nil || ok {
			return release, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// sweep removes sessions not written for a week.
func sweep(root string, now time.Time) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if fi, err := os.Stat(filepath.Join(root, e.Name(), "state.json")); err == nil &&
			now.Sub(fi.ModTime()) > 7*24*time.Hour {
			_ = os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}
