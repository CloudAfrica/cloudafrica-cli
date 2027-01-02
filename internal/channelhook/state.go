package channelhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
)

const (
	maxRefs  = 10  // the server's cap for a session
	maxShown = 200 // the server's cap on shownIds
	maxTitle = 100 // the server's cap on a session's title, in characters
)

// state is one Claude session's cache. It holds no credential and no post content. The title is the person's own text.
type state struct {
	Profile    string    `json:"profile"`
	AccountID  string    `json:"accountId"`
	Started    time.Time `json:"started"`
	Registered bool      `json:"registered,omitempty"`
	Handle     string    `json:"handle,omitempty"`
	Greeted    bool      `json:"greeted,omitempty"`    // told its handle and the rules
	Warned     bool      `json:"warned,omitempty"`     // the person told why it is not registered
	CapNoticed bool      `json:"capNoticed,omitempty"` // told that the line cap holds posts back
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
	// The session's name in Claude Code, and what the server answered to it.
	TitleWanted   string    `json:"titleWanted,omitempty"`
	TitleAccepted string    `json:"titleAccepted,omitempty"`
	TitleRefused  string    `json:"titleRefused,omitempty"`
	TitleTried    time.Time `json:"titleTried,omitzero"` // the last rename to TitleWanted
}

// want records the name Claude Code gives the session. Only some events carry one, so "" changes nothing.
func (s *state) want(title string) {
	if r := []rune(title); len(r) > maxTitle {
		title = string(r[:maxTitle])
	}
	if title != "" && title != s.TitleWanted {
		// A rename that got no answer may still have reached the server, so the accepted name is no longer known.
		s.TitleWanted, s.TitleAccepted, s.TitleTried = title, "", time.Time{}
	}
}

// title is the name to register with: the wanted one, unless the server refused it.
func (s *state) title() string {
	if s.TitleWanted == s.TitleRefused {
		return ""
	}
	return s.TitleWanted
}

// OpenSession is the channel's id for a Claude session, or "" unless the hooks registered it under acct and it
// has not ended. cacheDir is the Runner's CacheDir.
func OpenSession(cacheDir, sessionID string, acct Account) string {
	if cacheDir == "" || sessionID == "" {
		return ""
	}
	cs := ClientSession(sessionID)
	data, err := os.ReadFile(filepath.Join(cacheDir, "channel", cs, "state.json"))
	if err != nil {
		return ""
	}
	var s state
	if json.Unmarshal(data, &s) != nil || !s.Registered || s.Ended ||
		s.Profile != acct.Profile || s.AccountID != acct.AccountID {
		return ""
	}
	return cs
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
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return s, err
	default:
		// Starting over would forget the session's account, so a damaged cache sends nothing until it is swept.
		if err := json.Unmarshal(data, &s); err != nil {
			return state{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	fn(&s)
	data, err = json.Marshal(s)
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
