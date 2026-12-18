// Package channelhook is the agent channel's client side: the repo-to-account map, the Claude Code hooks
// and the settings that run them.
package channelhook

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Checkout is the git checkout a directory is in; the zero value is "not in one".
type Checkout struct {
	Top    string
	Key    string // the repo key, "" when the checkout has no usable remote
	Branch string
}

func git(ctx context.Context, dir string, args ...string) string {
	out, err := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-C", dir}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\r\n")
}

// Lookup resolves dir's checkout.
func Lookup(ctx context.Context, dir string) Checkout {
	top := git(ctx, dir, "rev-parse", "--show-toplevel")
	if top == "" {
		return Checkout{}
	}
	url := git(ctx, dir, "remote", "get-url", "upstream")
	if url == "" {
		url = git(ctx, dir, "remote", "get-url", "origin")
	}
	return Checkout{Top: filepath.Clean(top), Key: RepoKey(url), Branch: git(ctx, dir, "branch", "--show-current")}
}

var (
	scheme   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)
	hostPort = regexp.MustCompile(`^([^/:]+):[0-9]+/`)
	scpHost  = regexp.MustCompile(`^([^/:]+):`)
)

// RepoKey is a git remote URL as host/path, lowercased, without scheme, user, port or .git. It is "" for a
// remote that names no host, such as a local path.
func RepoKey(remote string) string {
	s := scheme.ReplaceAllString(remote, "")
	hadScheme := s != remote
	if i := strings.Index(s, "@"); i >= 0 && !strings.Contains(s[:i], "/") {
		s = s[i+1:]
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
	if hadScheme {
		s = hostPort.ReplaceAllString(s, "$1/")
	}
	s = strings.ToLower(scpHost.ReplaceAllString(s, "$1/"))
	if strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") || !strings.Contains(s, "/") {
		return ""
	}
	return s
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
	co := Lookup(ctx, dir)
	if co.Key == "" {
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
