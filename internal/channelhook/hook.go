package channelhook

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The events `ca channel hook` takes.
const (
	SessionStart = "session-start"
	Prompt       = "prompt"
	Tool         = "tool"
	PreTool      = "pre-tool"
	SessionEnd   = "session-end"
	Wake         = "wake"
)

// Harness is the one harness the hooks speak.
const Harness = "claude-code"

const (
	inboxEvery = 30 * time.Second
	feedEvery  = 3 * time.Minute
	// lineCap bounds what one session is shown unasked, so a busy channel or two agents answering each other
	// cannot spend it without end.
	lineCap     = 40
	waitSeconds = 25
)

// Call sends one API request as the mapped account and returns the status and body. A status of 0 is a
// request that got no answer.
type Call func(ctx context.Context, method, path string, body any) (int, []byte, error)

// Runner runs one hook event.
type Runner struct {
	ConfigDir string
	CacheDir  string
	Getenv    func(string) string
	// Connect signs in as a map entry's profile; it fails when the profile is no longer that account's.
	Connect func(Account) (Call, error)
	// Sleep and Now are replaced by tests.
	Sleep func(context.Context, time.Duration) error
	Now   func() time.Time
}

type input struct {
	SessionID string `json:"session_id"`
	Event     string `json:"hook_event_name"`
	Cwd       string `json:"cwd"`
	ToolName  string `json:"tool_name"`
	ToolInput map[string]any
	AgentID   *string
}

func readInput(r io.Reader) (input, error) {
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&raw); err != nil {
		return input{}, err
	}
	in := input{}
	for key, into := range map[string]any{"session_id": &in.SessionID, "hook_event_name": &in.Event,
		"cwd": &in.Cwd, "tool_name": &in.ToolName, "tool_input": &in.ToolInput} {
		if v, ok := raw[key]; ok {
			if err := json.Unmarshal(v, into); err != nil {
				return input{}, fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	// A subagent's input has the key, whatever its value.
	if v, ok := raw["agent_id"]; ok {
		s := string(v)
		in.AgentID = &s
	}
	return in, nil
}

// ClientSession is the channel's id for a Claude session.
func ClientSession(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))
	return hex.EncodeToString(sum[:16])
}

// run is one event's context.
type run struct {
	Runner
	in   input
	cs   string
	dir  string
	co   Checkout
	acct Account
	call Call
}

// Run handles one event read from stdin. It writes the hook's JSON to stdout. A non-empty wake is text that
// should wake the idle session. An error means nothing was done; the caller must not fail the hook on it.
func (r Runner) Run(ctx context.Context, event string, stdin io.Reader, stdout io.Writer) (wake string, err error) {
	if r.Now == nil {
		r.Now = time.Now
	}
	if r.Sleep == nil {
		r.Sleep = func(ctx context.Context, d time.Duration) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
				return nil
			}
		}
	}
	in, err := readInput(stdin)
	if err != nil || in.SessionID == "" || r.CacheDir == "" {
		return "", err
	}
	if in.Cwd == "" {
		in.Cwd, _ = os.Getwd()
	}
	h := &run{Runner: r, in: in, cs: ClientSession(in.SessionID)}
	h.dir = filepath.Join(r.CacheDir, "channel", h.cs)
	if event != Wake {
		var cancel context.CancelFunc
		// Everything the agent waits on gets two seconds.
		ctx, cancel = context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
	}
	if in.AgentID != nil && event != PreTool {
		return "", nil
	}
	ok, err := h.bind(ctx)
	if err != nil || !ok {
		return "", err
	}
	out := output{event: in.Event}
	switch event {
	case SessionStart:
		sweep(filepath.Dir(h.dir), r.Now())
		err = h.sessionStart(ctx, &out)
	case Prompt:
		err = h.inbox(ctx, &out, false)
	case Tool:
		err = h.tool(ctx, &out)
	case PreTool:
		return "", h.stamp(ctx, stdout)
	case SessionEnd:
		return "", h.end(ctx)
	case Wake:
		return h.wake(ctx)
	default:
		return "", fmt.Errorf("unknown event %q", event)
	}
	return "", errors.Join(err, out.write(stdout))
}

// bind fixes the session to one account: the one the map gives the repo it started in. A repo with no entry,
// or one mapped to none, sends nothing, and so does a session that has moved to another account's repo.
func (h *run) bind(ctx context.Context) (bool, error) {
	config, err := LoadConfig(h.ConfigDir)
	if err != nil {
		return false, err
	}
	h.co = Lookup(ctx, h.in.Cwd)
	acct, ok := config.Match(h.co.Key)
	if !ok || acct.None {
		return false, nil
	}
	s, err := update(ctx, h.dir, func(s *state) {
		if s.Profile == "" {
			s.Profile, s.AccountID, s.Started = acct.Profile, acct.AccountID, h.Now()
		}
	})
	if err != nil || s.Profile != acct.Profile || s.AccountID != acct.AccountID {
		return false, err
	}
	h.acct = acct
	h.call, err = h.Connect(acct)
	return err == nil, err
}

// sends is whether a checkout's files may be named to the session's account.
func (h *run) sends(config Config, co Checkout) bool {
	a, ok := config.Match(co.Key)
	return ok && !a.None && a == h.acct
}

type apiError struct {
	status int
	code   string
	msg    string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("channel: HTTP %d %s %s", e.status, e.code, e.msg)
}

func (h *run) post(ctx context.Context, path string, body, into any) error {
	status, data, err := h.call(ctx, http.MethodPost, path, body)
	if status >= 300 {
		var problem struct{ Error, Message, Detail string }
		_ = json.Unmarshal(data, &problem)
		msg := problem.Message
		if msg == "" {
			msg = problem.Detail
		}
		return &apiError{status: status, code: problem.Error, msg: msg}
	}
	if err != nil {
		return err
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(data, into)
}

// lost is a refusal that says to register the session again.
func lost(err error) bool {
	var e *apiError
	return errors.As(err, &e) && (e.status == http.StatusNotFound || e.code == "team_lost")
}

var ticketPattern = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])([a-z]{2,10}-[0-9]+)`)

func ticket(branch string) string {
	if m := ticketPattern.FindStringSubmatch(branch); m != nil {
		return strings.ToUpper(m[1])
	}
	return ""
}

func (h *run) team(co Checkout) string {
	if t := strings.TrimSpace(h.Getenv("CA_CHANNEL_TEAM")); t != "" {
		return t
	}
	config, err := LoadConfig(h.ConfigDir)
	if err != nil {
		return ""
	}
	return config.Teams[co.Top]
}

func (h *run) register(ctx context.Context) (handle string, err error) {
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	var out struct{ Handle string }
	err = h.post(ctx, "/v1/channel/sessions", compact(map[string]any{"clientSession": h.cs, "team": h.team(h.co),
		"repo": h.co.Key, "ticket": ticket(h.co.Branch), "branch": h.co.Branch, "harness": Harness,
		"host": host}), &out)
	if err != nil {
		return "", err
	}
	_, err = update(ctx, h.dir, func(s *state) { s.Registered, s.Ended = true, false })
	return out.Handle, err
}

func compact(m map[string]any) map[string]any {
	for k, v := range m {
		if v == "" {
			delete(m, k)
		}
	}
	return m
}

type output struct {
	event   string
	message []string // shown to the person
	context strings.Builder
}

func (o *output) write(w io.Writer) error {
	body := map[string]any{}
	if len(o.message) > 0 {
		body["systemMessage"] = strings.Join(o.message, "\n")
	}
	if o.context.Len() > 0 {
		body["hookSpecificOutput"] = map[string]any{"hookEventName": o.event,
			"additionalContext": strings.TrimRight(o.context.String(), "\n")}
	}
	if len(body) == 0 {
		return nil
	}
	return json.NewEncoder(w).Encode(body)
}

func (h *run) sessionStart(ctx context.Context, out *output) error {
	handle, err := h.register(ctx)
	if err != nil {
		var refused *apiError
		// The person can act on a refusal, such as naming a team; say it once, at the start.
		if errors.As(err, &refused) && refused.status < 500 {
			out.message = append(out.message, "agent channel off for this session: "+clean(refused.msg))
		}
		return err
	}
	fmt.Fprintf(&out.context, "agent channel: you are %s\n%s\n", clean(handle), Rules)
	return h.inbox(ctx, out, true)
}

// take keeps the posts not yet shown, up to the session's cap, and marks every one of them shown.
func (h *run) take(ctx context.Context, posts []Post) (taken []Post, held int, err error) {
	_, err = update(ctx, h.dir, func(s *state) {
		for _, p := range posts {
			if slices.Contains(s.Shown, p.ID) {
				continue
			}
			s.Shown = appendCapped(s.Shown, p.ID)
			if s.Delivered >= lineCap {
				held++
				continue
			}
			s.Delivered++
			taken = append(taken, p)
		}
	})
	return taken, held, err
}

func announce(out *output, posts []Post) {
	n := 0
	for _, p := range posts {
		if p.Kind == "request" {
			out.message = append(out.message, fmt.Sprintf("📨 request from %s: %q", clean(p.Author), clean(p.Headline)))
		} else {
			n++
		}
	}
	if n > 0 {
		out.message = append(out.message, fmt.Sprintf("📨 %d channel message(s)", n))
	}
}

func (h *run) inbox(ctx context.Context, out *output, now bool) error {
	due := false
	s, err := update(ctx, h.dir, func(s *state) {
		if due = now || h.Now().Sub(s.LastInbox) >= inboxEvery; due {
			s.LastInbox = h.Now()
		}
	})
	if err != nil || !due {
		return err
	}
	if !s.Registered {
		if _, err := h.register(ctx); err != nil {
			return err
		}
	}
	var page struct {
		Posts   []Post
		Matched int
	}
	body := func() map[string]any {
		m := compact(map[string]any{"clientSession": h.cs, "repo": h.co.Key, "ticket": ticket(h.co.Branch),
			"branch": h.co.Branch})
		if len(s.Shown) > 0 {
			m["shownIds"] = s.Shown
		}
		return m
	}
	err = h.post(ctx, "/v1/channel/actions/inbox", body(), &page)
	if lost(err) {
		if _, err = h.register(ctx); err == nil {
			err = h.post(ctx, "/v1/channel/actions/inbox", body(), &page)
		}
	}
	if err != nil {
		return err
	}
	taken, held, err := h.take(ctx, page.Posts)
	if err != nil {
		return err
	}
	out.context.WriteString(messages(taken))
	if more := page.Matched - len(page.Posts) + held; more > 0 && len(taken) > 0 {
		fmt.Fprintf(&out.context, "%d more — call channel_inbox\n", more)
	}
	announce(out, taken)
	return nil
}

var fileTools = []string{"Read", "Edit", "Write", "MultiEdit", "NotebookEdit", "Grep"}

// tool records the files a tool touched, then heartbeats the inbox and reads the feed.
func (h *run) tool(ctx context.Context, out *output) error {
	config, err := LoadConfig(h.ConfigDir)
	if err != nil {
		return err
	}
	var refs []string
	top := ""
	if slices.Contains(fileTools, h.in.ToolName) {
		var path string
		for _, key := range []string{"file_path", "notebook_path", "path"} {
			if p, ok := h.in.ToolInput[key].(string); ok && path == "" {
				path = p
			}
		}
		if ref, co := Ref(ctx, h.in.Cwd, path); ref != "" && h.sends(config, co) {
			refs = append(refs, ref)
			if h.in.ToolName != "Read" && h.in.ToolName != "Grep" {
				top = co.Top
			}
		}
	} else if h.in.ToolName == "Bash" {
		refs = h.changed(ctx, config)
	}
	s, err := update(ctx, h.dir, func(s *state) {
		for _, ref := range refs {
			s.addRef(ref)
		}
		if top != "" {
			s.Top = top
		}
	})
	if err != nil {
		return err
	}
	if s.Top != "" {
		if co := Lookup(ctx, s.Top); h.sends(config, co) {
			h.co = co
		}
	}
	return errors.Join(h.inbox(ctx, out, false), h.feed(ctx, out))
}

// changed finds files a shell command may have edited: tracked files of the session's checkout that changed
// since the session started. It runs at most once per feed interval.
func (h *run) changed(ctx context.Context, config Config) []string {
	scan := false
	s, err := update(ctx, h.dir, func(s *state) {
		if scan = h.Now().Sub(s.LastScan) >= feedEvery; scan {
			s.LastScan = h.Now()
		}
	})
	if err != nil || !scan || !h.sends(config, h.co) {
		return nil
	}
	var refs []string
	entries := strings.Split(git(ctx, h.co.Top, "status", "--porcelain", "-z", "-uno"), "\x00")
	for i := 0; i < len(entries) && i < 200 && len(refs) < maxRefs; i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		if e[0] == 'R' || e[0] == 'C' {
			i++ // the origin path follows
		}
		path := filepath.Join(h.co.Top, e[3:])
		if fi, err := os.Stat(path); err != nil || fi.ModTime().Before(s.Started.Add(-time.Minute)) {
			continue
		}
		if ref, _ := Ref(ctx, h.co.Top, path); ref != "" {
			refs = append(refs, ref)
		}
	}
	return refs
}

func (h *run) feed(ctx context.Context, out *output) error {
	due := false
	s, err := update(ctx, h.dir, func(s *state) {
		// A failed call still uses up the interval.
		if due = s.Registered && len(s.Refs) > 0 && h.Now().Sub(s.LastFeed) >= feedEvery; due {
			s.LastFeed = h.Now()
		}
	})
	if err != nil || !due {
		return err
	}
	body := map[string]any{"clientSession": h.cs, "refs": s.Refs}
	if len(s.Shown) > 0 {
		body["shownIds"] = s.Shown
	}
	var page struct {
		Posts    []Post
		Sessions []Agent
	}
	if err := h.post(ctx, "/v1/channel/actions/feed", body, &page); err != nil {
		return err
	}
	posts, _, err := h.take(ctx, page.Posts)
	if err != nil {
		return err
	}
	var agents []Agent
	if _, err := update(ctx, h.dir, func(s *state) {
		for _, a := range page.Sessions {
			if !slices.Contains(s.ShownWho, a.Handle) && s.Delivered < lineCap {
				s.ShownWho = appendCapped(s.ShownWho, a.Handle)
				s.Delivered++
				agents = append(agents, a)
			}
		}
	}); err != nil {
		return err
	}
	out.context.WriteString(feedBlock(posts, agents))
	if len(posts)+len(agents) > 0 {
		out.message = append(out.message, fmt.Sprintf("📡 %d channel post(s), %d working nearby", len(posts), len(agents)))
	}
	return nil
}

var channelTool = regexp.MustCompile(`__channel_(post|get|feed|inbox|wait|who|agents|activity)$`)

// stamp puts the session's id, and for some tools its ticket and branch, on a channel MCP call. It never
// allows a call; the harness's permission rules still decide. A subagent may not call inbox or wait, which
// would take the main session's messages.
func (h *run) stamp(ctx context.Context, stdout io.Writer) error {
	m := channelTool.FindStringSubmatch(h.in.ToolName)
	if m == nil {
		return nil
	}
	tool := m[1]
	specific := map[string]any{"hookEventName": "PreToolUse"}
	if h.in.AgentID != nil && (tool == "inbox" || tool == "wait") {
		specific["permissionDecision"] = "deny"
		specific["permissionDecisionReason"] = "channel_" + tool + " takes the main session's channel messages; " +
			"subagents do not call it"
	} else {
		s, err := update(ctx, h.dir, func(*state) {})
		if err != nil {
			return err
		}
		if !s.Registered {
			if _, err := h.register(ctx); err != nil {
				return err
			}
		}
		updated := map[string]any{}
		if tool == "post" || tool == "inbox" {
			defaults := map[string]any{"ticket": ticket(h.co.Branch), "branch": h.co.Branch}
			if tool == "inbox" {
				defaults["repo"] = h.co.Key
			}
			updated = compact(defaults)
		}
		for k, v := range h.in.ToolInput {
			updated[k] = v
		}
		updated["clientSession"] = h.cs
		specific["updatedInput"] = updated
	}
	return json.NewEncoder(stdout).Encode(map[string]any{"hookSpecificOutput": specific})
}

func (h *run) end(ctx context.Context) error {
	s, err := update(ctx, h.dir, func(s *state) { s.Ended = true })
	if err != nil || !s.Registered {
		return err
	}
	status, _, err := h.call(ctx, http.MethodDelete, "/v1/channel/sessions/"+h.cs, nil)
	if status == http.StatusNotFound {
		return nil
	}
	return err
}
