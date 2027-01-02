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
	renameEvery = 30 * time.Second
	// renameFor leaves a prompt's two seconds room for the inbox.
	renameFor = time.Second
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
	Title     string `json:"session_title"`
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
	for key, into := range map[string]any{"session_id": &in.SessionID, "session_title": &in.Title, "hook_event_name": &in.Event,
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
	out  *output // nil for an event that shows nothing
	log  error   // what went wrong without stopping the event
}

// Run handles one event read from stdin. It writes the hook's JSON to stdout. A non-empty wake is text that
// should wake the idle session. The caller must not fail the hook on an error.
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
	defer func() {
		if err = errors.Join(err, h.log); err != nil {
			err = fmt.Errorf("session %s: %w", h.cs, err)
		}
	}()
	if event != Wake {
		var cancel context.CancelFunc
		// Everything the agent waits on gets two seconds.
		ctx, cancel = context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
	}
	if in.AgentID != nil && event != PreTool {
		return "", nil
	}
	out := output{event: in.Event}
	if event == SessionStart || event == Prompt || event == Tool {
		h.out = &out
	}
	ok, err := h.bind(ctx)
	if err != nil || !ok {
		return "", err
	}
	switch event {
	case SessionStart:
		sweep(filepath.Dir(h.dir), r.Now())
		err = h.sessionStart(ctx, &out)
	case Prompt:
		h.rename(ctx)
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

// bind fixes the session to one account: the one the map gives the first mapped repo it is seen in. A repo
// with no entry, or one mapped to none, sends nothing, and so does a session that has moved to another
// account's repo.
func (h *run) bind(ctx context.Context) (bool, error) {
	config, err := LoadConfig(h.ConfigDir)
	if err != nil {
		return false, err
	}
	if h.co, err = Lookup(ctx, h.in.Cwd); err != nil {
		return false, err
	}
	acct, ok := config.Match(h.co.Key)
	if !ok || acct.None {
		return false, nil
	}
	s, err := update(ctx, h.dir, func(s *state) {
		if s.Profile == "" {
			s.Profile, s.AccountID, s.Started = acct.Profile, acct.AccountID, h.Now()
		}
		// An event that shows something is proof the session is open again. So is a watcher that starts with a
		// resumed session, which can run before the session start hook does.
		if h.out != nil || h.in.Event == "SessionStart" {
			s.Ended = false
		}
		// A name given in another account's repo stays out: a later registration would send it to this account.
		if s.Profile == acct.Profile && s.AccountID == acct.AccountID {
			s.want(h.in.Title)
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

var errEnded = errors.New("channel: the session has ended")

type apiError struct {
	status int
	msg    string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("channel: HTTP %d %s", e.status, e.msg)
}

func (h *run) post(ctx context.Context, path string, body, into any) error {
	status, data, err := h.call(ctx, http.MethodPost, path, body)
	if status >= 300 {
		var problem struct{ Title, Detail string } // RFC 9457
		_ = json.Unmarshal(data, &problem)
		msg := problem.Detail
		if msg == "" {
			msg = problem.Title
		}
		return &apiError{status: status, msg: msg}
	}
	if err != nil {
		return err
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(data, into)
}

// lost is a refusal that says to register the session again: the server does not know it (404), or its team
// is gone (409).
func lost(err error) bool {
	var e *apiError
	return errors.As(err, &e) && (e.status == http.StatusNotFound || e.status == http.StatusConflict)
}

// live posts for the registered session, registering it again once when the server has lost it.
func (h *run) live(ctx context.Context, path string, body, into any) error {
	err := h.post(ctx, path, body, into)
	if !lost(err) {
		return err
	}
	if err := h.register(ctx); err != nil {
		return err
	}
	return h.post(ctx, path, body, into)
}

var ticketPattern = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])([a-z]{2,10}-[0-9]+)`)

func ticket(branch string) string {
	if m := ticketPattern.FindStringSubmatch(branch); m != nil {
		return strings.ToUpper(m[1])
	}
	return ""
}

func (h *run) team(ctx context.Context, co Checkout) string {
	if t := strings.TrimSpace(h.Getenv("CA_CHANNEL_TEAM")); t != "" {
		return t
	}
	config, err := LoadConfig(h.ConfigDir)
	if err != nil {
		return ""
	}
	return config.Team(ctx, co)
}

func (h *run) register(ctx context.Context) error {
	err := h.registerIn(ctx, h.team(ctx, h.co))
	return errors.Join(err, h.refused(ctx, err))
}

// rename sends a name the server has not answered yet. A failure is only logged: the session works without it.
func (h *run) rename(ctx context.Context) {
	due := false
	_, err := update(ctx, h.dir, func(s *state) {
		// A session that is not registered sends its name when it registers.
		if due = s.Registered && s.title() != "" && s.title() != s.TitleAccepted &&
			h.Now().Sub(s.TitleTried) >= renameEvery; due {
			s.TitleTried = h.Now()
		}
	})
	if err == nil && due {
		ctx, cancel := context.WithTimeout(ctx, renameFor)
		defer cancel()
		// With no team the server keeps the session's own, also when this checkout maps to another one.
		err = h.registerIn(ctx, "")
	}
	if err != nil {
		h.log = errors.Join(h.log, fmt.Errorf("session title: %w", err))
	}
}

// registerIn registers the session, or refreshes it. A title the server refuses is left out, so that it does not
// cost the session its channel.
func (h *run) registerIn(ctx context.Context, team string) error {
	// One at a time: a watcher can register while a prompt renames, and the last answer read must be for the last
	// title the server stored.
	release, err := lockWithin(ctx, filepath.Join(h.dir, "register.lock"))
	if err != nil {
		return err
	}
	defer release()
	s, err := update(ctx, h.dir, func(*state) {})
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	var out struct{ Handle string }
	title, refused := s.title(), ""
	body := compact(map[string]any{"clientSession": h.cs, "team": team, "repo": h.co.Key,
		"ticket": ticket(h.co.Branch), "branch": h.co.Branch, "harness": Harness, "host": host, "title": title})
	err = h.post(ctx, "/v1/channel/sessions", body, &out)
	var refusal *apiError
	if title != "" && errors.As(err, &refusal) && refusal.status == http.StatusBadRequest {
		// A 400 does not say which field it is about. Only a registration that passes without the title shows it
		// was the title.
		titleErr := err
		delete(body, "title")
		if err = h.post(ctx, "/v1/channel/sessions", body, &out); err == nil {
			title, refused = "", title
			h.log = errors.Join(h.log, fmt.Errorf("session title refused: %w", titleErr))
		}
	}
	if err != nil {
		return err
	}
	s, err = update(ctx, h.dir, func(s *state) {
		s.Registered, s.Handle = true, out.Handle
		if title != "" {
			s.TitleAccepted = title
		}
		if refused != "" {
			s.TitleRefused = refused
		}
	})
	if err != nil || !s.Ended {
		return err
	}
	// The session ended while this registration was on its way, so it goes again.
	_, _, err = h.call(ctx, http.MethodDelete, "/v1/channel/sessions/"+h.cs, nil)
	return errors.Join(errEnded, err)
}

// refused tells the person, once, why the session is not registered: they can act on a refusal, such as by
// naming a team.
func (h *run) refused(ctx context.Context, cause error) error {
	var refusal *apiError
	if h.out == nil || !errors.As(cause, &refusal) || refusal.status >= 500 {
		return nil
	}
	first := false
	_, err := update(ctx, h.dir, func(s *state) { first, s.Warned = !s.Warned, true })
	if err == nil && first {
		h.out.message = append(h.out.message, "agent channel: could not register this session: "+clean(refusal.msg))
	}
	return err
}

// greet names the session and gives the receiving rules.
func (h *run) greet(ctx context.Context, out *output) error {
	s, err := update(ctx, h.dir, func(s *state) { s.Greeted = true })
	if err == nil {
		fmt.Fprintf(&out.context, "agent channel: you are %s\n%s\n", clean(s.Handle), Rules)
	}
	return err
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
	if err := h.register(ctx); err != nil {
		return err
	}
	if err := h.greet(ctx, out); err != nil {
		return err
	}
	return h.inbox(ctx, out, true)
}

// take splits the posts not yet shown into those under the session's cap and those held back by it, and marks
// every one of them shown.
func (h *run) take(ctx context.Context, posts []Post) (taken, held []Post, err error) {
	_, err = update(ctx, h.dir, func(s *state) {
		for _, p := range posts {
			if slices.Contains(s.Shown, p.ID) {
				continue
			}
			s.Shown = appendCapped(s.Shown, p.ID)
			if s.Delivered >= lineCap {
				held = append(held, p)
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
		if err := h.register(ctx); err != nil {
			return err
		}
	}
	if !s.Greeted {
		if err := h.greet(ctx, out); err != nil {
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
	if err := h.live(ctx, "/v1/channel/actions/inbox", body(), &page); err != nil {
		return err
	}
	taken, held, err := h.take(ctx, page.Posts)
	if err != nil {
		return err
	}
	out.context.WriteString(messages(taken))
	if more := page.Matched - len(page.Posts) + len(held); more > 0 && len(taken) > 0 {
		fmt.Fprintf(&out.context, "%d more — call channel_inbox\n", more)
	}
	announce(out, taken)
	if len(held) == 0 {
		return nil
	}
	return h.capNotice(ctx, out, held)
}

// capNotice says what the line cap held back: the person hears of every request, and the session is told once
// that it has reached the cap.
func (h *run) capNotice(ctx context.Context, out *output, held []Post) error {
	for _, p := range held {
		if p.Kind == "request" {
			out.message = append(out.message, fmt.Sprintf("📨 request from %s held back at the session's line cap: %q",
				clean(p.Author), clean(p.Headline)))
		}
	}
	first := false
	_, err := update(ctx, h.dir, func(s *state) { first, s.CapNoticed = !s.CapNoticed, true })
	if err == nil && first {
		out.context.WriteString("channel line cap reached: later posts are not shown here — call channel_inbox or channel_feed\n")
	}
	return err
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
		if refs, err = h.changed(ctx, config); err != nil {
			return err
		}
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
		if co, err := Lookup(ctx, s.Top); err == nil && h.sends(config, co) {
			h.co = co
		}
	}
	return errors.Join(h.inbox(ctx, out, false), h.feed(ctx, config, out))
}

// changed finds files a shell command may have edited: tracked files of the session's checkout that changed
// since the session started. It runs at most once per feed interval.
func (h *run) changed(ctx context.Context, config Config) ([]string, error) {
	scan := false
	s, err := update(ctx, h.dir, func(s *state) {
		if scan = h.Now().Sub(s.LastScan) >= feedEvery; scan {
			s.LastScan = h.Now()
		}
	})
	if err != nil || !scan || !h.sends(config, h.co) {
		return nil, err
	}
	var refs []string
	status, err := git(ctx, h.co.Top, "status", "--porcelain", "-z", "-uno")
	if err != nil {
		return nil, fmt.Errorf("git status in %s: %w", h.co.Top, err)
	}
	entries := strings.Split(status, "\x00")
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
		if ref, co := Ref(ctx, h.co.Top, path); ref != "" && h.sends(config, co) {
			refs = append(refs, ref)
		}
	}
	return refs, nil
}

// feed sends the files the session touched, less those of a repo that no longer maps to its account.
func (h *run) feed(ctx context.Context, config Config, out *output) error {
	due := false
	s, err := update(ctx, h.dir, func(s *state) {
		s.Refs = slices.DeleteFunc(s.Refs, func(ref string) bool {
			key, _, _ := strings.Cut(strings.TrimPrefix(ref, "repo:"), ":")
			return !h.sends(config, Checkout{Key: key})
		})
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
	if err := h.live(ctx, "/v1/channel/actions/feed", body, &page); err != nil {
		return err
	}
	posts, held, err := h.take(ctx, page.Posts)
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
	if len(held) == 0 {
		return nil
	}
	return h.capNotice(ctx, out, held)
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
			if err := h.register(ctx); err != nil {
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
