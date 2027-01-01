package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/channelhook"
	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

// mapRepo sets the repo map entry for pattern to profile's account, giving the profile one if it has none.
func (h *harness) mapRepo(pattern, profileName string) {
	h.t.Helper()
	p, err := h.store.Load(profileName)
	if err != nil {
		h.t.Fatal(err)
	}
	if p.AccountID == "" {
		p.AccountID = "acct-" + profileName
		if err := h.store.Save(profileName, p); err != nil {
			h.t.Fatal(err)
		}
	}
	config, err := channelhook.LoadConfig(h.store.Dir)
	if err != nil {
		h.t.Fatal(err)
	}
	if config.Repos == nil {
		config.Repos = map[string]channelhook.Account{}
	}
	config.Repos[pattern] = channelhook.Account{Profile: profileName, AccountID: p.AccountID}
	if err := config.Save(h.store.Dir); err != nil {
		h.t.Fatal(err)
	}
}

const (
	sessionsRoute = "POST /v1/channel/sessions"
	inboxRoute    = "POST /v1/channel/actions/inbox"
	waitRoute     = "POST /v1/channel/actions/wait"
	feedRoute     = "POST /v1/channel/actions/feed"
)

// checkout makes a git checkout with the given remote and returns its directory.
func checkout(t *testing.T, remote string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "feature/acme-7-login"}, {"remote", "add", "origin", remote}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	return dir
}

// channel is a signed-in harness whose map sends github.com/acme/* to the default profile.
func channel(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	h.seed("default", compute(), time.Now().Add(time.Hour))
	h.mapRepo("github.com/acme/*", "default")
	h.cacheDir = t.TempDir()
	h.dir = checkout(t, "git@github.com:acme/app.git")
	canned(h, map[string]fakeapi.Canned{
		sessionsRoute:           {Body: `{"handle":"ann~abc123/app-ACME-7"}`},
		inboxRoute:              {Body: `{"posts":[],"matched":0}`},
		feedRoute:               {Body: `{"posts":[],"sessions":[]}`},
		"GET /v1/memory-stores": {Body: `{"data":[]}`},
	})
	return h, h.dir
}

// hook runs one hook event with the input a Claude session in dir would send.
func (h *harness) hook(event, dir string, more map[string]any) int {
	h.t.Helper()
	in := map[string]any{"session_id": "s1", "cwd": dir, "hook_event_name": "E"}
	for k, v := range more {
		in[k] = v
	}
	data, err := json.Marshal(in)
	if err != nil {
		h.t.Fatal(err)
	}
	h.stdin = string(data)
	return h.run("channel", "hook", event, "--harness", "claude-code")
}

func (h *harness) sent() string { return strings.Join(h.fake.WriteURLs, "\n") }

func TestARepoWithNoAccountSendsNothing(t *testing.T) {
	for name, prepare := range map[string]func(h *harness) string{
		"unmapped": func(h *harness) string { return checkout(t, "git@github.com:me/private.git") },
		"mapped to none": func(h *harness) string {
			h.mustRun("channel", "setup", "--repo", "github.com/acme/app", "--none")
			return h.dir
		},
		"map file inside the repo": func(h *harness) string {
			dir := checkout(t, "git@github.com:me/private.git")
			c := channelhook.Config{Repos: map[string]channelhook.Account{"*": {Profile: "default", AccountID: "acc-1"}}}
			if err := c.Save(dir); err != nil {
				t.Fatal(err)
			}
			return dir
		},
		"profile signed in elsewhere": func(h *harness) string {
			p, _ := h.store.Load("default")
			p.AccountID = "acc-2"
			if err := h.store.Save("default", p); err != nil {
				t.Fatal(err)
			}
			return h.dir
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := channel(t)
			dir := prepare(h)
			if code := h.hook("session-start", dir, nil); code != ExitOK || h.stdout.Len() != 0 {
				t.Errorf("hook: exit %d, %s", code, h.stdout)
			}
			h.dir = dir
			if code := h.run("memory-stores", "list"); code == ExitOK {
				t.Error("memory-stores list was not refused")
			}
			if code := h.run("channel", "sessions", "create"); code == ExitOK {
				t.Error("channel sessions create was not refused")
			}
			if h.sent() != "" {
				t.Errorf("sent: %s", h.sent())
			}
		})
	}
}

func TestARepoUsesItsOwnAccountsToken(t *testing.T) {
	h, _ := channel(t)
	other := h.seed("other", compute(), time.Now().Add(time.Hour))
	other.AccountID = "acc-other"
	if err := h.store.Save("other", other); err != nil {
		t.Fatal(err)
	}
	h.mapRepo("github.com/other/*", "other")
	dir := checkout(t, "https://github.com/other/tool.git")
	h.env["CLOUDAFRICA_TOKEN"] = "cak_env"
	h.hook("session-start", dir, nil)
	if len(h.fake.Writes) == 0 {
		t.Fatalf("nothing sent; %s %s", h.stdout, h.stderr)
	}
	for _, r := range h.fake.Writes {
		if got := r.Header.Get("Authorization"); got != "Bearer "+other.AccessToken {
			t.Errorf("%s sent %q", r.URL.Path, got)
		}
	}
}

func TestHookSessionStartRegistersAndShowsTheInbox(t *testing.T) {
	h, dir := channel(t)
	h.fake.Canned[inboxRoute] = fakeapi.Canned{Body: `{"posts":[{"id":"0123456789","kind":"request","author":"bo",` +
		`"headline":"is <staging> free?","tier":"same-team"}],"matched":1}`}
	if code := h.hook("session-start", dir, nil); code != ExitOK {
		t.Fatalf("exit %d, %s", code, h.stderr)
	}
	for _, want := range []string{"ann~abc123/app-ACME-7", "[ch:01234567] bo · request — is ‹staging› free?",
		"request from bo", `trust=\"same-team\"`, "needs your person's say"} {
		if !strings.Contains(strings.ReplaceAll(h.stdout.String(), `\u003c`, "<"), want) {
			t.Errorf("output lacks %q: %s", want, h.stdout)
		}
	}
	reg := h.fake.Bodies[0]
	if reg["clientSession"] != channelhook.ClientSession("s1") || reg["repo"] != "github.com/acme/app" ||
		reg["ticket"] != "ACME-7" || reg["harness"] != "claude-code" || reg["team"] != nil {
		t.Errorf("register body %v", reg)
	}
	h.env["CA_CHANNEL_TEAM"] = "platform"
	h.hook("session-start", dir, nil)
	if got := h.fake.Bodies[len(h.fake.Bodies)-2]["team"]; got != "platform" {
		t.Errorf("CA_CHANNEL_TEAM not sent: %v", got)
	}
	if h.stdout.Len() == 0 || strings.Contains(h.stdout.String(), "bo · request") {
		t.Errorf("a shown post came back: %s", h.stdout)
	}
}

func TestHookReadsTheFeedForTouchedFiles(t *testing.T) {
	h, dir := channel(t)
	private := checkout(t, "git@github.com:me/private.git")
	h.hook("session-start", dir, nil)
	h.hook("tool", dir, map[string]any{"tool_name": "Edit",
		"tool_input": map[string]any{"file_path": filepath.Join(private, "secret/plan.go")}})
	h.hook("tool", dir, map[string]any{"tool_name": "Edit",
		"tool_input": map[string]any{"file_path": "src/login.go"}})
	var refs []any
	for _, b := range h.fake.Bodies {
		if r, ok := b["refs"].([]any); ok {
			refs = r
		}
	}
	if len(refs) != 1 || refs[0] != "repo:github.com/acme/app:src/login.go" {
		t.Errorf("feed refs %v; sent %s", refs, h.sent())
	}
}

func TestHookStampsChannelCalls(t *testing.T) {
	h, dir := channel(t)
	call := func(tool string, sub bool) string {
		more := map[string]any{"tool_name": "mcp__cloudafrica__channel_" + tool,
			"tool_input": map[string]any{"headline": "x", "clientSession": "forged"}}
		if sub {
			more["agent_id"] = "a1"
		}
		if code := h.hook("pre-tool", dir, more); code != ExitOK {
			t.Fatalf("exit %d", code)
		}
		return h.stdout.String()
	}
	post := call("post", false)
	if !strings.Contains(post, channelhook.ClientSession("s1")) || strings.Contains(post, "forged") ||
		!strings.Contains(post, `"ticket":"ACME-7"`) || strings.Contains(post, `"permissionDecision"`) {
		t.Errorf("post: %s", post)
	}
	for _, tool := range []string{"inbox", "wait"} {
		if got := call(tool, true); !strings.Contains(got, `"deny"`) {
			t.Errorf("subagent %s: %s", tool, got)
		}
	}
	if got := call("post", true); strings.Contains(got, `"deny"`) {
		t.Errorf("a subagent may post: %s", got)
	}
}

func TestHookWakesTheIdleSession(t *testing.T) {
	h, dir := channel(t)
	h.hook("session-start", dir, nil)
	h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[{"id":"w1","kind":"note","author":"bo",` +
		`"headline":"deploy done","tier":"same-team"}],"outcome":"delivered"}`}
	if code := h.hook("wake", dir, nil); code != channelhook.WakeExit || !strings.Contains(h.stderr.String(), "deploy done") ||
		h.stdout.Len() != 0 {
		t.Errorf("exit %d, stdout %s, stderr %s", code, h.stdout, h.stderr)
	}
	h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[],"outcome":"replaced"}`}
	if code := h.hook("wake", dir, nil); code != ExitOK || h.stderr.Len() != 0 {
		t.Errorf("replaced: exit %d, %s", code, h.stderr)
	}
	h.hook("session-end", dir, nil)
	before := len(h.fake.Writes)
	if code := h.hook("wake", dir, nil); code != ExitOK || len(h.fake.Writes) != before {
		t.Errorf("an ended session still waits: exit %d, %s", code, h.sent())
	}
}

func TestAWorktreeTakesItsMainCheckoutsTeam(t *testing.T) {
	h, dir := channel(t)
	h.dir = dir
	h.mustRun("channel", "setup", "--team", "platform")
	for _, args := range [][]string{{"commit", "-q", "--allow-empty", "-m", "x"}, {"worktree", "add", "-q", "wt"}} {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	wt := filepath.Join(dir, "wt")
	h.hook("session-start", wt, nil)
	if got := h.fake.Bodies[0]["team"]; got != "platform" {
		t.Errorf("hook team %v", got)
	}
	h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[],"outcome":"replaced"}`}
	h.dir = wt
	h.mustRun("channel", "watch", "--client-session", "cs9")
	if got := h.fake.Bodies[len(h.fake.Bodies)-2]["team"]; got != "platform" {
		t.Errorf("watch team %v", got)
	}

	// A worktree's own team wins over the main checkout's.
	h.mustRun("channel", "setup", "--team", "infra")
	h.mustRun("channel", "watch", "--client-session", "cs9")
	if got := h.fake.Bodies[len(h.fake.Bodies)-2]["team"]; got != "infra" {
		t.Errorf("watch team of a worktree with its own %v", got)
	}
	h.dir = dir
	h.mustRun("channel", "watch", "--client-session", "cs9")
	if got := h.fake.Bodies[len(h.fake.Bodies)-2]["team"]; got != "platform" {
		t.Errorf("main checkout team %v", got)
	}
}

func TestHookDoesNothingUnderGrokOrWaitsHeadless(t *testing.T) {
	h, dir := channel(t)
	h.hook("session-start", dir, nil)
	sent := h.sent()
	h.env["CLAUDE_CODE_ENTRYPOINT"] = "sdk-cli"
	if code := h.hook("wake", dir, nil); code != ExitOK || h.sent() != sent {
		t.Errorf("a headless run waited: exit %d, %s", code, h.sent())
	}
	if h.hook("session-start", dir, nil); h.sent() == sent {
		t.Error("a headless run did not register")
	}
	h.env["CLAUDE_CODE_ENTRYPOINT"] = "cli"
	h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[],"outcome":"replaced"}`}
	sent = h.sent()
	if h.hook("wake", dir, nil); h.sent() == sent {
		t.Error("an interactive run did not wait")
	}
	sent = h.sent()
	delete(h.env, "CLAUDE_CODE_ENTRYPOINT")
	h.env["GROK_SESSION_ID"] = "g1"
	for _, event := range []string{"session-start", "wake", "session-end"} {
		if code := h.hook(event, dir, nil); code != ExitOK || h.sent() != sent || h.stdout.Len() != 0 {
			t.Errorf("grok %s: exit %d, %s", event, code, h.sent())
		}
	}
}

func TestHookNeverFails(t *testing.T) {
	h, dir := channel(t)
	h.fake.Canned[sessionsRoute] = fakeapi.Canned{Status: 500, Body: "boom"}
	for _, args := range [][]string{{"session-start", "--harness", "claude-code"}, {"nonsense", "--harness", "claude-code"},
		{"prompt", "--bogus"}, {}} {
		h.stdin = `{"session_id":"s1","cwd":` + strconv.Quote(dir) + `}`
		if code := h.run(append([]string{"channel", "hook"}, args...)...); code != ExitOK {
			t.Errorf("%v: exit %d, %s", args, code, h.stderr)
		}
	}
	h.stdin = "not json"
	if code := h.run("channel", "hook", "prompt", "--harness", "claude-code"); code != ExitOK {
		t.Errorf("bad input: exit %d", code)
	}
}

func TestChannelWatchPrintsPostsAndEndsItsSession(t *testing.T) {
	h, _ := channel(t)
	h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[{"id":"w1","headline":"a <b>","tier":"same-team"}],` +
		`"outcome":"replaced"}`}
	h.mustRun("channel", "watch", "--ref", "ticket:ACME-1", "--client-session", "cs9")
	if got := h.stdout.String(); got != `{"id":"w1","headline":"a <b>","tier":"same-team"}`+"\n" {
		t.Errorf("stdout %q", got)
	}
	// Another watcher took the session over, so it is not ended.
	if want := []string{sessionsRoute, feedRoute, waitRoute}; h.sent() != strings.Join(want, "\n") ||
		!strings.Contains(h.stderr.String(), "another watcher") {
		t.Errorf("sent %s, stderr %s", h.sent(), h.stderr)
	}
	h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[],"outcome":"busy"}`}
	h.mustRun("channel", "watch", "--client-session", "cs9")
	if !strings.HasSuffix(h.sent(), "DELETE /v1/channel/sessions/cs9") {
		t.Errorf("an interrupted watcher did not end its session: %s", h.sent())
	}
}

func TestChannelWatchStopsWhenItsAccountChanges(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*harness) error
		says   string
	}{
		"the map sends nothing": {func(h *harness) error {
			return channelhook.Config{Repos: map[string]channelhook.Account{"*": {None: true}}}.Save(h.store.Dir)
		}, "repo map"},
		"the profile is signed in elsewhere": {func(h *harness) error {
			p, err := h.store.Load("default")
			if err != nil {
				return err
			}
			p.AccountID = "acc-2"
			return h.store.Save("default", p)
		}, "no longer signed in"},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := channel(t)
			h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[],"outcome":"busy"}`}
			slept := 0
			// The change happens while the watcher waits to try again.
			h.hookSleep = func(context.Context, time.Duration) error {
				if slept++; slept > 1 {
					return context.Canceled
				}
				return tc.change(h)
			}
			if h.run("channel", "watch", "--client-session", "cs9") == 0 {
				t.Error("watch went on after its account changed")
			}
			want := []string{sessionsRoute, waitRoute, "DELETE /v1/channel/sessions/cs9"}
			if h.sent() != strings.Join(want, "\n") || !strings.Contains(h.stderr.String(), tc.says) {
				t.Errorf("sent %s, stderr %s", h.sent(), h.stderr)
			}
		})
	}
}

const closedNote = "closed teams are left out"

// readsWithASession are the reads that take the Claude Code session's id, with the route each one calls.
var readsWithASession = map[string][]string{
	"GET /v1/channel/agents":       {"channel", "agents", "list"},
	"GET /v1/channel/activity":     {"channel", "activity"},
	"POST /v1/channel/actions/who": {"channel", "who", "--ticket", "ACME-1"},
	feedRoute:                      {"channel", "feed", "--ref", "ticket:ACME-1"},
}

// lastSession is the clientSession of the last request to route.
func (h *harness) lastSession(route string) string {
	h.t.Helper()
	if strings.HasPrefix(route, "GET ") {
		got := h.fake.ReadURLs[len(h.fake.ReadURLs)-1]
		if !strings.HasPrefix(got, route) {
			h.t.Fatalf("last read %s, want %s", got, route)
		}
		_, id, _ := strings.Cut(got, "clientSession=")
		return id
	}
	if got := h.fake.WriteURLs[len(h.fake.WriteURLs)-1]; got != route {
		h.t.Fatalf("last write %s, want %s", got, route)
	}
	id, _ := h.fake.Bodies[len(h.fake.Bodies)-1]["clientSession"].(string)
	return id
}

func withReads(h *harness) {
	for route, answer := range map[string]fakeapi.Canned{
		"GET /v1/channel/agents":       {Body: `{"agents":[],"matched":0}`},
		"GET /v1/channel/activity":     {Body: `{"days":7,"kinds":[]}`},
		"POST /v1/channel/actions/who": {Body: `{"sessions":[],"matchedSessions":0,"claims":[],"matchedClaims":0}`},
		"POST /v1/channel/posts":       {Status: 201, Body: `{"id":"p1"}`},
		"GET /v1/channel/posts/p1":     {Body: `{"id":"p1","headline":"h"}`},
	} {
		h.fake.Canned[route] = answer
	}
}

func TestChannelCommandsTakeTheClaudeCodeSession(t *testing.T) {
	h, dir := channel(t)
	withReads(h)
	h.hook("session-start", dir, nil)
	h.env["CLAUDE_CODE_SESSION_ID"] = "s1"
	mine := channelhook.ClientSession("s1")
	for route, args := range readsWithASession {
		h.mustRun(args...)
		if got := h.lastSession(route); got != mine || strings.Contains(h.stderr.String(), closedNote) {
			t.Errorf("%v sent session %q; stderr %s", args, got, h.stderr)
		}
		h.mustRun(append(args, "--client-session", "other")...)
		if got := h.lastSession(route); got != "other" {
			t.Errorf("%v: the flag lost to the default: %q", args, got)
		}
	}
	h.mustRun("channel", "posts", "get", "p1")
	if got := h.lastSession("GET /v1/channel/posts/p1"); got != mine {
		t.Errorf("posts get sent session %q", got)
	}
	h.mustRun("channel", "posts", "create", "--kind", "claim", "--headline", "h", "--ref", "ticket:ACME-1")
	if got := h.lastSession("POST /v1/channel/posts"); got != mine {
		t.Errorf("post sent session %q", got)
	}
	h.mustRun("channel", "feed", "--data", `{"clientSession":"data","refs":["ticket:ACME-1"]}`)
	if got := h.lastSession(feedRoute); got != "data" || strings.Contains(h.stderr.String(), closedNote) {
		t.Errorf("--data sent session %q; stderr %s", got, h.stderr)
	}
	h.mustRun("channel", "feed", "--data", `{"refs":["ticket:ACME-1"]}`)
	if got := h.lastSession(feedRoute); got != "" || !strings.Contains(h.stderr.String(), closedNote) {
		t.Errorf("--data with no session sent %q; stderr %s", got, h.stderr)
	}
	// A subagent has the same id, and would take the main session's posts.
	h.mustRun("channel", "inbox")
	if got := h.lastSession(inboxRoute); got != "" {
		t.Errorf("inbox sent session %q", got)
	}
	if code := h.run("channel", "wait"); code != ExitUsage {
		t.Errorf("wait: exit %d", code)
	}
}

func TestChannelReadsWithNoSessionSayClosedTeamsAreLeftOut(t *testing.T) {
	for name, prepare := range map[string]func(h *harness, dir string){
		"outside Claude Code": func(h *harness, _ string) { delete(h.env, "CLAUDE_CODE_SESSION_ID") },
		"never registered":    func(h *harness, _ string) { h.env["CLAUDE_CODE_SESSION_ID"] = "s2" },
		"registration refused": func(h *harness, dir string) {
			h.fake.Canned[sessionsRoute] = fakeapi.Canned{Status: 409, Body: problem409}
			h.hook("session-start", dir, map[string]any{"session_id": "s3"})
			h.env["CLAUDE_CODE_SESSION_ID"] = "s3"
		},
		"ended": func(h *harness, dir string) { h.hook("session-end", dir, nil) },
		"Grok":  func(h *harness, _ string) { h.env["GROK_SESSION_ID"] = "g1" },
		"the profile's earlier account": func(h *harness, _ string) {
			p, err := h.store.Load("default")
			if err != nil {
				h.t.Fatal(err)
			}
			p.AccountID = "acc-new"
			if err := h.store.Save("default", p); err != nil {
				h.t.Fatal(err)
			}
			h.mapRepo("github.com/acme/*", "default")
		},
		"another account's session": func(h *harness, _ string) {
			_, h.dir = h.secondAccount()
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, dir := channel(t)
			withReads(h)
			h.fake.Canned["DELETE /v1/channel/sessions/"+channelhook.ClientSession("s1")] = fakeapi.Canned{Status: 204}
			h.hook("session-start", dir, nil)
			h.env["CLAUDE_CODE_SESSION_ID"] = "s1"
			prepare(h, dir)
			for route, args := range readsWithASession {
				for _, format := range []string{"json", "table"} {
					h.mustRun(append(args, "-o", format)...)
					if got := h.lastSession(route); got != "" || strings.Count(h.stderr.String(), closedNote) != 1 {
						t.Errorf("%v -o %s sent session %q; stderr %s", args, format, got, h.stderr)
					}
				}
			}
			if code := h.run("channel", "posts", "create", "--kind", "claim", "--headline", "h", "--ref", "a:b"); code != ExitUsage ||
				!strings.Contains(h.stderr.String(), "--client-session is required") {
				t.Errorf("post: exit %d, %s", code, h.stderr)
			}
		})
	}
}

// A resumed session still reads as ended until its session start hook runs, and its watcher can come first.
func TestAWakeThatStartsWithAResumedSessionWaits(t *testing.T) {
	h, dir := channel(t)
	h.fake.Canned["DELETE /v1/channel/sessions/"+channelhook.ClientSession("s1")] = fakeapi.Canned{Status: 204}
	h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[],"outcome":"replaced"}`}
	h.hook("session-start", dir, nil)
	h.hook("session-end", dir, nil)
	sent := h.sent()
	if h.hook("wake", dir, map[string]any{"hook_event_name": "Stop"}); h.sent() != sent {
		t.Errorf("a watcher waited for an ended session: %s", h.sent())
	}
	h.hook("wake", dir, map[string]any{"hook_event_name": "SessionStart"})
	if got := h.fake.WriteURLs[len(h.fake.WriteURLs)-1]; got != waitRoute {
		t.Errorf("last write %s", got)
	}
}

func TestAWakeThatStartsBeforeTheSessionRegistersWaits(t *testing.T) {
	h, dir := channel(t)
	h.fake.Canned[waitRoute] = fakeapi.Canned{Body: `{"posts":[],"outcome":"replaced"}`}
	slept := 0
	h.hookSleep = func(context.Context, time.Duration) error {
		if slept++; slept == 1 {
			h.hook("session-start", dir, nil)
		}
		return nil
	}
	h.hook("wake", dir, map[string]any{"hook_event_name": "SessionStart"})
	if got := h.sent(); slept != 1 || !strings.HasPrefix(got, sessionsRoute) || !strings.HasSuffix(got, waitRoute) {
		t.Errorf("slept %d times, sent %s", slept, got)
	}
}

// The server drops an idle session, and refuses one whose team is gone, with no word to the hooks' record.
func TestAReadWhoseFilledInSessionIsRefusedRunsWithoutOne(t *testing.T) {
	const ranWithout = "the command ran without one"
	for _, status := range []int{404, 409} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			h, dir := channel(t)
			withReads(h)
			h.hook("session-start", dir, nil)
			h.env["CLAUDE_CODE_SESSION_ID"] = "s1"
			refusal := fakeapi.Canned{Status: status, Body: fmt.Sprintf(`{"title":"Refused","status":%d,"detail":"register again"}`, status)}
			reads := map[string][]string{"GET /v1/channel/posts/p1": {"channel", "posts", "get", "p1"}}
			maps.Copy(reads, readsWithASession)
			for route, args := range reads {
				h.fake.Once = map[string][]fakeapi.Canned{route: {refusal}}
				h.mustRun(args...)
				closed := strings.Contains(h.stderr.String(), closedNote)
				if got := h.lastSession(route); got != "" || !strings.Contains(h.stderr.String(), ranWithout) ||
					closed != (args[1] != "posts") {
					t.Errorf("%v: session %q; stderr %s", args, got, h.stderr)
				}
				h.fake.Once = map[string][]fakeapi.Canned{route: {refusal}}
				if code := h.run(append(args, "--client-session", "other")...); code != ExitAPI ||
					strings.Contains(h.stderr.String(), ranWithout) {
					t.Errorf("%v with a given session: exit %d, %s", args, code, h.stderr)
				}
				h.fake.Once = map[string][]fakeapi.Canned{route: {refusal, refusal}}
				if code := h.run(args...); code != ExitAPI || strings.Contains(h.stderr.String(), ranWithout) {
					t.Errorf("%v refused twice: exit %d, %s", args, code, h.stderr)
				}
			}
			for route, args := range map[string][]string{
				feedRoute:                {"channel", "feed"},
				"POST /v1/channel/posts": {"channel", "posts", "create", "--kind", "claim", "--headline", "h", "--ref", "a:b"},
			} {
				sent := len(h.fake.WriteURLs)
				h.fake.Once = map[string][]fakeapi.Canned{route: {refusal}}
				if code := h.run(args...); code != ExitAPI || len(h.fake.WriteURLs) != sent+1 ||
					!strings.Contains(h.stderr.String(), filledInHint) {
					t.Errorf("%v: exit %d, %d requests, %s", args, code, len(h.fake.WriteURLs)-sent, h.stderr)
				}
			}
		})
	}
}

func TestAReadThatFailsOtherwiseIsNotRepeatedWithoutItsSession(t *testing.T) {
	h, dir := channel(t)
	withReads(h)
	h.hook("session-start", dir, nil)
	h.env["CLAUDE_CODE_SESSION_ID"] = "s1"
	h.fake.Canned["GET /v1/channel/agents"] = fakeapi.Canned{Status: 403, Body: `{"title":"Forbidden","status":403}`}
	h.run("channel", "agents", "list")
	for _, got := range h.fake.ReadURLs {
		if strings.HasPrefix(got, "GET /v1/channel/agents") && !strings.Contains(got, "clientSession=") {
			t.Errorf("sent %s", got)
		}
	}
}
