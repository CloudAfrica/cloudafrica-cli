// Package channelhook is the agent channel's client side: the repo-to-account map, the Claude Code hooks
// and the settings that run them.
package channelhook

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/CloudAfrica/cloudafrica-cli/internal/shell"
)

// Checkout is the git checkout a directory is in; the zero value is "not in one".
type Checkout struct {
	Top    string
	Key    string // the repo key, "" when the checkout has no usable remote
	Branch string
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-C", dir}, args...)...)
	// A checkout's config can name programs for git to run, so git gets none of ca's credentials. The locale
	// keeps its messages the ones says looks for.
	cmd.Env = append(shell.WithoutCredentials(os.Environ()), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// mainWorktree is the main checkout of the repo top belongs to, or "" when git does not say.
func mainWorktree(ctx context.Context, top string) string {
	out, err := git(ctx, top, "worktree", "list", "--porcelain")
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(out, "\n")
	path, ok := strings.CutPrefix(strings.TrimRight(first, "\r"), "worktree ")
	if !ok {
		return ""
	}
	return filepath.Clean(path)
}

// says is whether git failed with one of these messages.
func says(err error, messages ...string) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	for _, m := range messages {
		if strings.Contains(string(exit.Stderr), m) {
			return true
		}
	}
	return false
}

// Lookup resolves dir's checkout. An error is git not answering, which must not read as "no remote": that
// matches a bare "*" entry.
func Lookup(ctx context.Context, dir string) (Checkout, error) {
	failed := func(err error) (Checkout, error) {
		return Checkout{}, fmt.Errorf("git could not tell which repo %s is in: %w", dir, err)
	}
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if says(err, "not a git repository", "must be run in a work tree") {
		return Checkout{}, nil
	}
	if err != nil {
		return failed(err)
	}
	url := ""
	for _, remote := range []string{"upstream", "origin"} {
		if url, err = git(ctx, top, "remote", "get-url", remote); err == nil {
			break
		}
		if !says(err, "No such remote") {
			return failed(err)
		}
	}
	branch, err := git(ctx, top, "branch", "--show-current")
	if err != nil {
		return failed(err)
	}
	return Checkout{Top: filepath.Clean(top), Key: RepoKey(url), Branch: branch}, nil
}

var (
	scheme   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)
	hostPort = regexp.MustCompile(`^([^/:]+):[0-9]+/`)
	scpHost  = regexp.MustCompile(`^([^/:]+):`)
	drive    = regexp.MustCompile(`^[A-Za-z]:`)
)

// normalise is a remote URL, or the start of one, as lowercased host/path without scheme, user or port.
func normalise(remote string) string {
	s := scheme.ReplaceAllString(remote, "")
	hadScheme := s != remote
	if i := strings.Index(s, "@"); i >= 0 && !strings.Contains(s[:i], "/") {
		s = s[i+1:]
	}
	if hadScheme {
		s = hostPort.ReplaceAllString(s, "$1/")
	}
	return strings.ToLower(scpHost.ReplaceAllString(s, "$1/"))
}

// local is whether a normalised remote starts like a path on this machine.
func local(s string) bool {
	first, _, _ := strings.Cut(s, "/")
	return first == "" || first == "." || first == ".." || first == "~"
}

// RepoKey is a git remote URL as host/path, lowercased, without scheme, user, port or .git. It is "" for a
// remote that names no host, such as a local path.
func RepoKey(remote string) string {
	if strings.Contains(remote, `\`) || drive.MatchString(remote) {
		return ""
	}
	s := normalise(strings.TrimSuffix(strings.TrimSuffix(remote, "/"), ".git"))
	if local(s) || strings.HasSuffix(s, "/") || !strings.Contains(s, "/") {
		return ""
	}
	return s
}

// Pattern is a repo-map pattern in the form Match compares: a repo key, or a prefix ending in "*". It takes a
// remote URL too.
func Pattern(s string) (string, error) {
	prefix, wild := strings.CutSuffix(s, "*")
	switch {
	case strings.Contains(prefix, "*"):
	case wild && prefix == "":
		return "*", nil
	case wild:
		if p := normalise(prefix); !local(p) && !strings.Contains(p, `\`) {
			return p + "*", nil
		}
	default:
		if key := RepoKey(s); key != "" {
			return key, nil
		}
	}
	return "", fmt.Errorf("%q is not a repo: give one as host/path, such as github.com/acme/app, or a prefix "+
		"ending in \"*\"", s)
}

const (
	maxRef          = 256
	maxPathSegments = 16
)

// Ref is the channel ref of a file, as repo:<key>:<path>, or "" when the file has none: it is outside a
// checkout with a remote, or its ref would break the server's shape (printable ASCII, no spaces).
func Ref(ctx context.Context, cwd, path string) (string, Checkout) {
	if path == "" {
		return "", Checkout{}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	dir, rest := filepath.Clean(path), ""
	for {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", Checkout{}
		}
		dir, rest = parent, filepath.Join(filepath.Base(dir), rest)
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	co, err := Lookup(ctx, dir)
	if err != nil || co.Key == "" {
		return "", co
	}
	rel, err := filepath.Rel(co.Top, filepath.Join(dir, rest))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", co
	}
	segments := strings.Split(filepath.ToSlash(rel), "/")
	segments = segments[:min(len(segments), maxPathSegments)]
	ref := "repo:" + co.Key + ":" + strings.Join(segments, "/")
	if len(ref) > maxRef || strings.ContainsFunc(ref, func(r rune) bool { return r <= ' ' || r > '~' || r == '<' || r == '>' }) {
		return "", co
	}
	return ref, co
}
