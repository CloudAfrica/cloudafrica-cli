package channelhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Account is one entry of the repo map: the profile whose account a repo's channel and memory calls use.
// None is a repo that sends nothing.
type Account struct {
	Profile   string `json:"profile,omitempty"`
	AccountID string `json:"accountId,omitempty"`
	None      bool   `json:"none,omitempty"`
}

// Config is the person's own map. It lives in their config directory and is never read from a repo, since a
// cloned repo could otherwise point an agent at another account.
type Config struct {
	// Repos maps a repo key, or a prefix ending in "*", to an account.
	Repos map[string]Account `json:"repos,omitempty"`
	// Teams maps a checkout's top directory to the team its sessions register under.
	Teams map[string]string `json:"teams,omitempty"`
}

// ConfigPath is the map's file under the config directory dir.
func ConfigPath(dir string) string { return filepath.Join(dir, "channel", "repos.json") }

// LoadConfig reads the map; a missing file is an empty one.
func LoadConfig(dir string) (Config, error) {
	c := Config{}
	data, err := os.ReadFile(ConfigPath(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", ConfigPath(dir), err)
	}
	// Repo keys are lowercase, and the file can be edited by hand. Of two entries that differ in case only,
	// the one that sends nothing wins.
	repos := map[string]Account{}
	for pattern, a := range c.Repos {
		key := strings.ToLower(pattern)
		if !repos[key].None {
			repos[key] = a
		}
	}
	c.Repos = repos
	return c, nil
}

// Save writes the map.
func (c Config) Save(dir string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(ConfigPath(dir), append(data, '\n'))
}

// Match is the entry for a repo key: the exact one, else the longest "*" prefix. ok is false for a repo with
// no entry. A key of "" (no checkout, or no remote) matches only a bare "*".
func (c Config) Match(key string) (Account, bool) {
	if a, ok := c.Repos[key]; ok && key != "" {
		return a, true
	}
	best, found := "", false
	for pattern := range c.Repos {
		prefix, wild := strings.CutSuffix(pattern, "*")
		if wild && strings.HasPrefix(key, prefix) && (!found || len(prefix) > len(best)) {
			best, found = prefix, true
		}
	}
	if !found {
		return Account{}, false
	}
	return c.Repos[best+"*"], true
}

// Team is the team recorded for a checkout. A linked worktree with none of its own takes its main checkout's.
func (c Config) Team(ctx context.Context, co Checkout) string {
	if t, ok := c.Teams[co.Top]; ok || len(c.Teams) == 0 || co.Top == "" {
		return t
	}
	return c.Teams[mainWorktree(ctx, co.Top)]
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
