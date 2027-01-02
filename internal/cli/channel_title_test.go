package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/channelhook"
	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

var (
	badTitle = fakeapi.Canned{Status: 400, Body: `{"status":400,"detail":"the title looks like it holds a secret"}`}
	down     = fakeapi.Canned{Status: 500, Body: `{"status":500,"detail":"down"}`}
)

func named(title string) map[string]any { return map[string]any{"session_title": title} }

// calls lists the writes of fn as "sessions", "sessions title=x" and "inbox".
func (h *harness) calls(fn func()) []string {
	h.t.Helper()
	from := len(h.fake.Writes)
	fn()
	var got []string
	for i, r := range h.fake.Writes[from:] {
		call := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if title, ok := h.fake.Bodies[from+i]["title"].(string); ok {
			call += " title=" + title
		}
		got = append(got, call)
	}
	return got
}

func (h *harness) wantCalls(what string, fn func(), want ...string) {
	h.t.Helper()
	if got := h.calls(fn); !slices.Equal(got, want) {
		h.t.Errorf("%s: sent %q, want %q; stderr %s", what, got, want, h.stderr)
	}
}

// age moves a time in the session's state file back.
func (h *harness) age(key string, by time.Duration) {
	h.t.Helper()
	path := filepath.Join(h.cacheDir, "channel", channelhook.ClientSession("s1"), "state.json")
	data, err := os.ReadFile(path)
	if err != nil {
		h.t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		h.t.Fatal(err)
	}
	old, _ := s[key].(string)
	at, err := time.Parse(time.RFC3339Nano, old)
	if err != nil {
		h.t.Fatalf("%s: %v", key, err)
	}
	s[key] = at.Add(-by)
	if data, err = json.Marshal(s); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) debugLog() string {
	data, _ := os.ReadFile(filepath.Join(h.cacheDir, "channel", "debug.log"))
	return string(data)
}

func TestHookSendsTheSessionsTitle(t *testing.T) {
	h, dir := channel(t)
	h.wantCalls("start", func() { h.hook("session-start", dir, named("mg-k8s")) }, "sessions title=mg-k8s", "inbox")
	h.wantCalls("same title", func() { h.hook("prompt", dir, named("mg-k8s")) })
	h.wantCalls("no title", func() { h.hook("prompt", dir, nil) })
	h.env["CA_CHANNEL_TEAM"] = "platform"
	h.wantCalls("rename inside 30 seconds", func() { h.hook("prompt", dir, named("mg-net")) }, "sessions title=mg-net")
	if team, ok := h.fake.Bodies[len(h.fake.Bodies)-1]["team"]; ok {
		t.Errorf("a rename sent team %v", team)
	}
	h.wantCalls("after the rename", func() { h.hook("prompt", dir, named("mg-net")) })
	h.wantCalls("a start without a title keeps it", func() { h.hook("session-start", dir, nil) },
		"sessions title=mg-net", "inbox")
	if log := h.debugLog(); log != "" {
		t.Errorf("logged: %s", log)
	}
}

func TestHookCutsALongTitle(t *testing.T) {
	h, dir := channel(t)
	h.hook("session-start", dir, named(strings.Repeat("é", 101)))
	if got := h.fake.Bodies[0]["title"]; got != strings.Repeat("é", 100) {
		t.Errorf("title %v", got)
	}
	h.wantCalls("the cut title is the accepted one", func() { h.hook("prompt", dir, named(strings.Repeat("é", 101))) })
}

func TestAToolCallRegistersWithTheStoredTitle(t *testing.T) {
	h, dir := channel(t)
	h.fake.Once = map[string][]fakeapi.Canned{sessionsRoute: {down}}
	h.wantCalls("failed start", func() { h.hook("session-start", dir, named("mg-k8s")) }, "sessions title=mg-k8s")
	h.wantCalls("tool", func() { h.hook("tool", dir, map[string]any{"tool_name": "Glob"}) },
		"sessions title=mg-k8s", "inbox")
}

func TestARefusedTitleDoesNotCostTheChannel(t *testing.T) {
	h, dir := channel(t)
	h.fake.Once = map[string][]fakeapi.Canned{sessionsRoute: {badTitle}}
	h.wantCalls("start", func() { h.hook("session-start", dir, named("cak_x")) }, "sessions title=cak_x", "sessions", "inbox")
	if strings.Contains(h.stdout.String(), "could not register") || !strings.Contains(h.stdout.String(), "you are ann") {
		t.Errorf("output: %s", h.stdout)
	}
	if log := h.debugLog(); !strings.Contains(log, "session title refused: channel: HTTP 400") {
		t.Errorf("log: %s", log)
	}
	h.wantCalls("the refused title again", func() { h.hook("prompt", dir, named("cak_x")) })
	h.wantCalls("a new start", func() { h.hook("session-start", dir, named("cak_x")) }, "sessions", "inbox")
	h.wantCalls("another title", func() { h.hook("prompt", dir, named("mg-k8s")) }, "sessions title=mg-k8s")
	h.fake.Once[sessionsRoute] = []fakeapi.Canned{badTitle}
	h.wantCalls("a refused rename", func() { h.hook("prompt", dir, named("cak_y")) }, "sessions title=cak_y", "sessions")
	if h.stdout.Len() != 0 {
		t.Errorf("a refused rename was shown: %s", h.stdout)
	}
}

// A 400 about something else, such as a missing team, must not count as a refusal of the title.
func TestATitleIsNotBlamedForAnotherRefusal(t *testing.T) {
	h, dir := channel(t)
	noTeam := fakeapi.Canned{Status: 400, Body: `{"status":400,"detail":"name a team"}`}
	h.fake.Once = map[string][]fakeapi.Canned{sessionsRoute: {noTeam, noTeam}}
	h.wantCalls("start", func() { h.hook("session-start", dir, named("mg-k8s")) }, "sessions title=mg-k8s", "sessions")
	if !strings.Contains(h.stdout.String(), "could not register this session: name a team") {
		t.Errorf("the person was not told: %s", h.stdout)
	}
	h.env["CA_CHANNEL_TEAM"] = "platform"
	h.wantCalls("next prompt", func() { h.hook("prompt", dir, named("mg-k8s")) }, "sessions title=mg-k8s", "inbox")
	if got := h.fake.Bodies[len(h.fake.Bodies)-2]["team"]; got != "platform" {
		t.Errorf("a first registration sent team %v", got)
	}
}

func TestAFailedRenameWaitsAndTheInboxIsStillRead(t *testing.T) {
	h, dir := channel(t)
	h.hook("session-start", dir, named("mg-k8s"))
	h.age("lastInbox", time.Minute)
	h.fake.Once = map[string][]fakeapi.Canned{sessionsRoute: {down}}
	h.wantCalls("failed rename", func() { h.hook("prompt", dir, named("mg-net")) }, "sessions title=mg-net", "inbox")
	if h.stdout.Len() != 0 || !strings.Contains(h.debugLog(), "session title: channel: HTTP 500") {
		t.Errorf("stdout %s, log %s", h.stdout, h.debugLog())
	}
	h.wantCalls("too soon", func() { h.hook("prompt", dir, named("mg-net")) })
	h.age("titleTried", 29*time.Second)
	h.wantCalls("still too soon", func() { h.hook("prompt", dir, named("mg-net")) })
	h.age("titleTried", 2*time.Second)
	h.wantCalls("after 30 seconds", func() { h.hook("prompt", dir, named("mg-net")) }, "sessions title=mg-net")
}

// The server may have stored a name whose answer was lost, so the old name is sent again.
func TestRenamingBackAfterALostAnswerIsSent(t *testing.T) {
	h, dir := channel(t)
	h.hook("session-start", dir, named("mg-k8s"))
	h.fake.Once = map[string][]fakeapi.Canned{sessionsRoute: {down}}
	h.wantCalls("lost answer", func() { h.hook("prompt", dir, named("mg-net")) }, "sessions title=mg-net")
	h.wantCalls("rename back", func() { h.hook("prompt", dir, named("mg-k8s")) }, "sessions title=mg-k8s")
}

func TestARenameRefusedForAnotherReasonIsNotShownAndKeepsTheTitle(t *testing.T) {
	for name, c := range map[string]struct {
		answers []fakeapi.Canned
		calls   []string
	}{
		"409": {[]fakeapi.Canned{{Status: 409, Body: `{"status":409,"detail":"the team is gone"}`}},
			[]string{"sessions title=mg-net", "inbox"}},
		"400 without the title too": {[]fakeapi.Canned{badTitle, badTitle},
			[]string{"sessions title=mg-net", "sessions", "inbox"}},
	} {
		t.Run(name, func(t *testing.T) {
			h, dir := channel(t)
			h.hook("session-start", dir, named("mg-k8s"))
			h.age("lastInbox", time.Minute)
			h.fake.Once = map[string][]fakeapi.Canned{sessionsRoute: c.answers}
			h.wantCalls("rename", func() { h.hook("prompt", dir, named("mg-net")) }, c.calls...)
			if h.stdout.Len() != 0 || !strings.Contains(h.debugLog(), "session title: channel: HTTP "+name[:3]) {
				t.Errorf("stdout %s, log %s", h.stdout, h.debugLog())
			}
			h.age("titleTried", 31*time.Second)
			h.wantCalls("after 30 seconds", func() { h.hook("prompt", dir, named("mg-net")) }, "sessions title=mg-net")
		})
	}
}

func TestANameFromAnotherAccountsRepoIsNotSent(t *testing.T) {
	h, dir := channel(t)
	h.seed("other", compute(), time.Now().Add(time.Hour))
	h.mapRepo("github.com/other/*", "other")
	h.hook("session-start", dir, named("mg-k8s"))
	h.wantCalls("in the other repo", func() {
		h.hook("prompt", checkout(t, "git@github.com:other/tool.git"), named("private"))
	})
	h.wantCalls("back in its own repo", func() { h.hook("prompt", dir, nil) })
}

func TestChannelTablesShowTheTitle(t *testing.T) {
	const agent = `{"handle":"ann/app","title":"mg-k8s","name":"Ann","team":"Platform","ticket":"ACME-7",` +
		`"branch":"main","lastSeen":"2027-01-02T04:00:00Z"}`
	for name, c := range map[string]struct {
		route, body, header, row string
		args                     []string
	}{
		"agents": {"GET /v1/channel/agents", `{"agents":[` + agent + `],"matched":1}`,
			"HANDLE TITLE NAME TEAM TICKET BRANCH LAST SEEN", "ann/app mg-k8s Ann Platform ACME-7 main",
			[]string{"channel", "agents", "list", "-o", "table"}},
		"who": {"POST /v1/channel/actions/who", `{"sessions":[` + agent + `],"posts":[]}`,
			"HANDLE TITLE NAME TEAM TICKET BRANCH LAST SEEN", "ann/app mg-k8s Ann Platform ACME-7 main",
			[]string{"channel", "who", "--ref", "ticket:ACME-7", "-o", "table"}},
		"create": {sessionsRoute, `{"clientSession":"cs1",` + agent[1:],
			"CLIENT SESSION HANDLE TITLE TEAM TICKET BRANCH LAST SEEN", "cs1 ann/app mg-k8s Platform ACME-7 main",
			[]string{"channel", "sessions", "create", "--title", "mg-k8s", "-o", "table"}},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := channel(t)
			h.fake.Canned[c.route] = fakeapi.Canned{Body: c.body}
			h.mustRun(c.args...)
			lines := strings.Split(h.stdout.String(), "\n")
			if len(lines) < 2 || strings.Join(strings.Fields(lines[0]), " ") != c.header ||
				!strings.HasPrefix(strings.Join(strings.Fields(lines[1]), " "), c.row) {
				t.Errorf("got %s", h.stdout)
			}
			if name == "create" && h.fake.Bodies[0]["title"] != "mg-k8s" {
				t.Errorf("sent %v", h.fake.Bodies[0])
			}
		})
	}
}
