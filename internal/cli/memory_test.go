package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

const storeID = "0b9f4c1e-7a2d-4e53-9c1a-5f3d8e6b2a40"

// withStore serves one memory store named team-notes, and the given routes.
func withStore(t *testing.T, routes map[string]fakeapi.Canned) *harness {
	t.Helper()
	h := signedIn(t)
	routes["GET /v1/memory-stores"] = fakeapi.Canned{Body: `{"data":[{"id":"` + storeID + `","name":"team-notes"}]}`}
	canned(h, routes)
	return h
}

func records(suffix string) string { return "/v1/memory-stores/" + storeID + suffix }

func TestMemoryExportWritesTheStreamAsItCame(t *testing.T) {
	const lines = "{\"content\":\"a\\tb\"}\n{\"content\":\"c\"}\n"
	h := withStore(t, map[string]fakeapi.Canned{"GET " + records("/export"): {Body: lines}})
	h.mustRun("memory-stores", "export", "team-notes")
	if got := h.stdout.String(); got != lines {
		t.Errorf("stdout = %q", got)
	}
	for _, flag := range [][]string{{"-q"}, {"-o", "json"}} {
		if code := h.run(append([]string{"memory-stores", "export", "team-notes"}, flag...)...); code != ExitUsage {
			t.Errorf("%v: exit %d", flag, code)
		}
	}
}

func TestMemoryExportFailures(t *testing.T) {
	h := withStore(t, map[string]fakeapi.Canned{"GET " + records("/export"): {Status: 404,
		Body: `{"title":"Not found","status":404,"detail":"No such memory store."}`}})
	if code := h.run("memory-stores", "export", storeID); code == ExitOK || h.stdout.Len() != 0 ||
		!strings.Contains(h.stderr.String(), "No such memory store") {
		t.Errorf("exit %d, stdout %q, stderr %s", code, h.stdout, h.stderr)
	}
	h = withStore(t, map[string]fakeapi.Canned{"GET " + records("/export"): {Body: "{}\n"}})
	h.failStdout = true
	if code := h.run("memory-stores", "export", "team-notes"); code == ExitOK ||
		!strings.Contains(h.stderr.String(), "incomplete") {
		t.Errorf("exit %d, stderr %s", code, h.stderr)
	}
}

func TestMemoryImport(t *testing.T) {
	const route = "POST "
	h := withStore(t, map[string]fakeapi.Canned{route + records("/actions/import"): {Body: `{"imported":1}`}})
	h.stdin = `{"content":"a"}` + "\n"
	h.mustRun("memory-stores", "import", "team-notes", "-d", "@-", "-o", "table")
	if got := h.fake.Writes[0].Header.Get("Content-Type"); got != "application/x-ndjson" {
		t.Errorf("content type %q", got)
	}
	if h.fake.Bodies[0]["content"] != "a" || !strings.Contains(h.stdout.String(), "IMPORTED") {
		t.Errorf("body %v, stdout %s", h.fake.Bodies, h.stdout)
	}
	for _, args := range [][]string{{}, {"-d", "  "}, {"-d", "@/does/not/exist"}} {
		if code := h.run(append([]string{"memory-stores", "import", "team-notes"}, args...)...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	h = withStore(t, map[string]fakeapi.Canned{route + records("/actions/import"): {Body: `{}`}})
	if code := h.run("memory-stores", "import", "team-notes", "-d", `{"content":"a"}`); code == ExitOK {
		t.Error("an answer with no count passed")
	}
}

// A 503 may follow the write, so neither write is sent twice.
func TestMemoryWritesAreNotRetried(t *testing.T) {
	down := fakeapi.Canned{Status: 503, Body: `{"title":"Unavailable","status":503}`}
	for name, c := range map[string]struct {
		route string
		args  []string
	}{
		"import": {"POST " + records("/actions/import"), []string{"memory-stores", "import", "team-notes", "-d", "{}"}},
		"create": {"POST " + records("/records"),
			[]string{"memory-stores", "records", "create", "--memory-store", "team-notes", "--content", "a"}},
	} {
		h := withStore(t, map[string]fakeapi.Canned{c.route: down})
		if code := h.run(c.args...); code == ExitOK {
			t.Errorf("%s: exit 0", name)
		}
		if len(h.fake.WriteURLs) != 1 || !strings.Contains(h.stderr.String(), "ca memory-stores records list") {
			t.Errorf("%s: writes %v, stderr %s", name, h.fake.WriteURLs, h.stderr)
		}
	}
}

func TestMemoryDeletesAskWhatTheyTake(t *testing.T) {
	for name, c := range map[string]struct {
		args []string
		want []string
	}{
		"store": {[]string{"memory-stores", "delete", "team-notes"}, []string{"team-notes", "every note"}},
		"subject": {[]string{"memory-stores", "records", "erase", "--memory-store", "team-notes", "--subject", "x"},
			[]string{`subject "x"`, "whoever owns it", "team-notes"}},
		"owner": {[]string{"memory-stores", "records", "erase", "--memory-store", "team-notes", "--owner", "user:1"},
			[]string{"owned by user:1", "team-notes"}},
		"note": {[]string{"memory-stores", "records", "delete", "n1", "--memory-store", "team-notes"},
			[]string{"record n1"}},
	} {
		h := withStore(t, map[string]fakeapi.Canned{})
		h.tty, h.stdin = true, "n\n"
		if code := h.run(c.args...); code == ExitOK || len(h.fake.WriteURLs) != 0 {
			t.Errorf("%s: exit %d, writes %v", name, code, h.fake.WriteURLs)
		}
		for _, want := range c.want {
			if !strings.Contains(h.stderr.String(), want) {
				t.Errorf("%s: question lacks %q: %s", name, want, h.stderr)
			}
		}
		h.tty = false
		if code := h.run(c.args...); code == ExitOK || len(h.fake.WriteURLs) != 0 {
			t.Errorf("%s: deleted off a terminal without --yes: %v", name, h.fake.WriteURLs)
		}
	}
}

func TestMemoryEraseSelector(t *testing.T) {
	h := withStore(t, map[string]fakeapi.Canned{
		"DELETE " + records("/records"): {Body: `{"deleted":2,"conventionsLeft":1}`},
	})
	erase := []string{"memory-stores", "records", "erase", "--memory-store", "team-notes", "--yes"}
	for _, extra := range [][]string{{}, {"--subject", "x", "--owner", "user:1"}} {
		if code := h.run(append(erase, extra...)...); code != ExitUsage || len(h.fake.WriteURLs) != 0 {
			t.Errorf("%v: exit %d, writes %v", extra, code, h.fake.WriteURLs)
		}
	}
	h.mustRun(append(erase, "--subject", "x y", "-q")...)
	if got := h.fake.WriteURLs[0]; got != "DELETE "+records("/records?subject=x+y") || h.stdout.Len() != 0 {
		t.Errorf("sent %s, stdout %q", got, h.stdout)
	}
}

// Another person's text stays on its row and cannot drive the terminal.
func TestMemoryTableCellsHoldNoControlCharacters(t *testing.T) {
	h := withStore(t, map[string]fakeapi.Canned{"GET " + records("/records"): {
		Body: `{"data":[{"id":"n1","content":"one\ntwo\u001b[2Jthree\u009b"}],"total":1}`}})
	h.mustRun("memory-stores", "records", "list", "--memory-store", "team-notes", "-o", "table")
	out := h.stdout.String()
	if strings.ContainsAny(out, "\x1b\u009b") || !strings.Contains(out, "one two [2Jthree") {
		t.Errorf("stdout = %q", out)
	}
}

func TestMemoryRecordCommands(t *testing.T) {
	h := withStore(t, map[string]fakeapi.Canned{
		"POST " + records("/records"):        {Body: `{"status":"DUPLICATE","id":"n1","embedded":true,"similar":[{}]}`},
		"PATCH " + records("/records/n1"):    {},
		"POST " + records("/actions/recall"): {Body: `{"hits":[{"record":{"id":"n1","content":"c"},"score":1}],"matched":1,"keywordOnly":true}`},
	})
	h.mustRun("memory-stores", "records", "create", "--memory-store", "team-notes", "--content", "c",
		"--tag", "a,b", "--ref", "r1", "-o", "table")
	body := h.fake.Bodies[0]
	if body["content"] != "c" || fmt.Sprint(body["tags"], body["refs"]) != "[a,b] [r1]" ||
		!strings.Contains(h.stderr.String(), "-o json") {
		t.Errorf("body %v, stderr %s", body, h.stderr)
	}
	// A replayed correction answers 200 with no body.
	h.mustRun("memory-stores", "records", "update", "n1", "--memory-store", "team-notes", "--content", "d")
	h.mustRun("memory-stores", "recall", "team-notes", "--query", "q", "--max-hits", "3", "-o", "table")
	if h.fake.Bodies[2]["limit"] != float64(3) || !strings.Contains(h.stderr.String(), "Only keywords") ||
		!strings.Contains(h.stdout.String(), "n1") {
		t.Errorf("body %v, stdout %s, stderr %s", h.fake.Bodies[2], h.stdout, h.stderr)
	}
}

func TestInboxNamesANewSession(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"POST /v1/channel/actions/inbox": {
		Body: `{"posts":[{"id":"p1","headline":"h"}],"matched":1,"session":{"clientSession":"s-9"}}`}})
	for _, flag := range [][]string{{"-o", "table"}, {"-q"}} {
		h.mustRun(append([]string{"channel", "inbox"}, flag...)...)
		if !strings.Contains(h.stderr.String(), "--client-session s-9") || !strings.Contains(h.stdout.String(), "p1") {
			t.Errorf("%v: stdout %s, stderr %s", flag, h.stdout, h.stderr)
		}
	}
}

// The lines go out byte for byte.
func TestMemoryImportSendsEveryLine(t *testing.T) {
	const lines = "{\"content\":\"a\"}\n{\"content\":\"b\"}\n"
	h := withStore(t, map[string]fakeapi.Canned{"POST " + records("/actions/import"): {Body: `{"imported":2}`}})
	h.stdin = lines
	h.mustRun("memory-stores", "import", "team-notes", "-d", "@-")
	sent, err := io.ReadAll(h.fake.Writes[0].Body)
	if err != nil || string(sent) != lines {
		t.Errorf("sent %q, %v", sent, err)
	}
}

// A failure that may follow the write says to look before writing again; a refusal does not.
func TestUnsureWritesSayToCheckFirst(t *testing.T) {
	const mayHave = "anyway"
	writes := map[string]struct {
		route string
		args  []string
		hint  string
	}{
		"import": {records("/actions/import"),
			[]string{"memory-stores", "import", "team-notes", "-d", "{}"}, "ca memory-stores records list"},
		"note": {records("/records"),
			[]string{"memory-stores", "records", "create", "--memory-store", "team-notes", "--content", "a"},
			"ca memory-stores records list"},
		"post": {"/v1/channel/posts",
			[]string{"channel", "posts", "create", "--client-session", "s", "--kind", "trap", "--headline", "h"},
			"could send it twice"},
	}
	for name, w := range writes {
		for answer, c := range map[string]struct {
			canned fakeapi.Canned
			unsure bool
		}{
			"503":      {fakeapi.Canned{Status: 503, Body: `{"title":"busy"}`}, true},
			"502":      {fakeapi.Canned{Status: 502, Body: `bad gateway`}, true},
			"no reply": {fakeapi.Canned{Drop: true}, true},
			"not JSON": {fakeapi.Canned{Body: `<html>`}, true},
			"400": {fakeapi.Canned{Status: 400,
				Body: `{"title":"Bad request","status":400,"detail":"line 2: content is empty"}`}, false},
		} {
			h := withStore(t, map[string]fakeapi.Canned{"POST " + w.route: c.canned})
			code := h.run(w.args...)
			said := h.stderr.String()
			h.fake.Mu.Lock()
			sent := len(h.fake.WriteURLs)
			h.fake.Mu.Unlock()
			if code == ExitOK || sent != 1 || strings.Contains(said, mayHave) != c.unsure ||
				c.unsure && !strings.Contains(said, w.hint) {
				t.Errorf("%s, %s: exit %d, sent %d, stderr %s", name, answer, code, sent, said)
			}
			if answer == "400" && !strings.Contains(said, "line 2: content is empty") {
				t.Errorf("%s: the server's reason is lost: %s", name, said)
			}
		}
	}
}

func TestMemoryImportWithNoCountSaysToCheckFirst(t *testing.T) {
	h := withStore(t, map[string]fakeapi.Canned{"POST " + records("/actions/import"): {Body: `{}`}})
	if code := h.run("memory-stores", "import", "team-notes", "-d", "{}"); code == ExitOK ||
		!strings.Contains(h.stderr.String(), "imported anyway") {
		t.Errorf("exit %d, stderr %s", code, h.stderr)
	}
}

// A connection that was never made wrote nothing.
func TestARefusedConnectionIsNoUnsureWrite(t *testing.T) {
	req, _ := http.NewRequestWithContext(singleShot(context.Background()), http.MethodPost, "http://127.0.0.1:1/", nil)
	_, err := (&singleShotTransport{base: http.DefaultTransport}).RoundTrip(req)
	var lost *lostReplyError
	if err == nil || errors.As(err, &lost) {
		t.Errorf("err = %v", err)
	}
}

// --quiet prints ids alone on stdout, and says on stderr what they leave out.
func TestQuietAgentCommandsSayWhatIdsLeaveOut(t *testing.T) {
	for name, c := range map[string]struct {
		route, body, stdout string
		args, notes         []string
	}{
		"duplicate": {"POST " + records("/records"), `{"status":"DUPLICATE","id":"n1"}`, "n1\n",
			[]string{"memory-stores", "records", "create", "--memory-store", "team-notes", "--content", "c"},
			[]string{"Not stored: n1"}},
		"recall": {"POST " + records("/actions/recall"),
			`{"hits":[{"record":{"id":"n1"},"score":1}],"matched":3,"keywordOnly":true}`, "n1\n",
			[]string{"memory-stores", "recall", "team-notes", "--query", "q"},
			[]string{"Only keywords", "1 of 3", "--max-hits"}},
		"feed": {"POST /v1/channel/actions/feed", `{"posts":[{"id":"p1"}],"matched":7}`, "p1\n",
			[]string{"channel", "feed", "--ref", "ticket:ACME-1"}, []string{"1 of 7", "--max-posts"}},
		"session": {"POST /v1/channel/sessions", `{"clientSession":"s-1","handle":"h"}`, "s-1\n",
			[]string{"channel", "sessions", "create"}, nil},
		"post": {"POST /v1/channel/posts", `{"id":"p9","threadId":"t1"}`, "p9\n",
			[]string{"channel", "posts", "create", "--client-session", "s", "--kind", "trap", "--headline", "h"}, nil},
	} {
		h := withStore(t, map[string]fakeapi.Canned{c.route: {Body: c.body}})
		h.mustRun(append(c.args, "-q")...)
		if h.stdout.String() != c.stdout {
			t.Errorf("%s: stdout %q", name, h.stdout)
		}
		for _, want := range c.notes {
			if !strings.Contains(h.stderr.String(), want) {
				t.Errorf("%s: stderr lacks %q: %s", name, want, h.stderr)
			}
		}
		if c.notes == nil && h.stderr.Len() != 0 {
			t.Errorf("%s: stderr %s", name, h.stderr)
		}
	}
}

func TestChannelPostGetShowsTheBody(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"GET /v1/channel/posts/p1": {Body: `{"id":"p1","body":"the detail","refs":["r"]}`}})
	h.mustRun("channel", "posts", "get", "p1", "-o", "table")
	if !strings.Contains(h.stdout.String(), "the detail") {
		t.Errorf("stdout %s", h.stdout)
	}
}

// A 201 with no body, only a Location, still names the new store.
func TestMemoryStoreCreateNamesTheNewStore(t *testing.T) {
	for flag, want := range map[string]string{
		"-q":     storeID + "\n",
		"-ojson": "{\n  \"id\": \"" + storeID + "\"\n}\n",
	} {
		h := signedIn(t)
		canned(h, map[string]fakeapi.Canned{"POST /v1/memory-stores": {Status: 201, Location: "/v1/memory-stores/" + storeID}})
		h.mustRun("memory-stores", "create", "--name", "team-notes", flag)
		if got := h.stdout.String(); got != want {
			t.Errorf("%s: stdout %q", flag, got)
		}
	}
}

func TestMemoryStoreCreatePrintsTheNewStore(t *testing.T) {
	const created = "2026-12-17T04:00:00Z"
	body := `{"id":"` + storeID + `","name":"team-notes","mode":"PLAIN","defaultStore":false,"hygiene":"AUTO","qualityEval":true,"createdAt":"` + created + `"}`
	for flag, want := range map[string]string{
		"-q": storeID,
		"-otable": "ID NAME MODE DEFAULT HYGIENE QUALITY EVAL CREATED " + storeID + " team-notes PLAIN no AUTO yes " +
			stamp(created),
	} {
		h := signedIn(t)
		canned(h, map[string]fakeapi.Canned{"POST /v1/memory-stores": {Status: 201, Body: body,
			Location: "/v1/memory-stores/" + storeID}})
		h.mustRun("memory-stores", "create", "--name", "team-notes", flag)
		if got := strings.Join(strings.Fields(h.stdout.String()), " "); got != strings.Join(strings.Fields(want), " ") {
			t.Errorf("%s: stdout %q", flag, h.stdout)
		}
	}
}

// The flag names differ from the API's field names, and a setting not given is not sent.
func TestMemoryStoreUpdateSendsOnlyTheGivenSettings(t *testing.T) {
	h := withStore(t, map[string]fakeapi.Canned{"PATCH /v1/memory-stores/" + storeID: {
		Body: `{"id":"` + storeID + `","name":"team-notes"}`}})
	h.mustRun("memory-stores", "update", "team-notes", "--admin", "user:1", "--peer-review-tag-prefix", "rule:",
		"--quality-eval=false")
	sent, err := io.ReadAll(h.fake.Writes[0].Body)
	const want = `{"admins":["user:1"],"peerReviewTagPrefixes":["rule:"],"qualityEval":false}`
	if err != nil || strings.TrimSpace(string(sent)) != want {
		t.Errorf("sent %s, %v", sent, err)
	}
}

func TestMemoryStoreUpdateWithNoSettingIsRefused(t *testing.T) {
	h := withStore(t, map[string]fakeapi.Canned{})
	if code := h.run("memory-stores", "update", "team-notes"); code != ExitUsage || len(h.fake.Writes) != 0 {
		t.Errorf("exit %d, %d writes, stderr %q", code, len(h.fake.Writes), h.stderr)
	}
}

func TestMemoryEvalRunsTable(t *testing.T) {
	const started, finished = "2026-12-17T01:00:00Z", "2026-12-17T02:30:00Z"
	path := "/v1/memory-stores/" + storeID + "/evals/runs"
	h := withStore(t, map[string]fakeapi.Canned{"GET " + path: {Body: `{"runs":[{"id":"run-1","startedAt":"` +
		started + `","finishedAt":"` + finished + `","partial":true,` +
		`"gatingFold":{"overall":{"hitAt5":0.75,"mrr":0.5}}}]}`}})
	head, rows := table(h, "memory-stores", "eval-runs", "list", "--memory-store", "team-notes", "--max-runs", "5")
	if head != "ID STARTED FINISHED PARTIAL HIT@5 MRR" {
		t.Errorf("header %q", head)
	}
	want := fmt.Sprint([][]string{strings.Fields("run-1 " + stamp(started) + " " + stamp(finished) + " yes 0.75 0.5")})
	if rows != want {
		t.Errorf("rows %s, want %s", rows, want)
	}
	if !slices.Contains(h.fake.ReadURLs, "GET "+path+"?limit=5") {
		t.Errorf("reads %v", h.fake.ReadURLs)
	}
}

func TestChannelActivityTable(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"GET /v1/channel/activity": {
		Body: `{"kinds":[{"kind":"trap","posted":3,"delivered":2,"opened":1}]}`}})
	head, rows := table(h, "channel", "activity", "--days", "30")
	if head != "KIND POSTED DELIVERED OPENED" || rows != "[[trap 3 2 1]]" {
		t.Errorf("header %q rows %s", head, rows)
	}
	if !slices.Contains(h.fake.ReadURLs, "GET /v1/channel/activity?days=30") {
		t.Errorf("reads %v", h.fake.ReadURLs)
	}
}

func TestChannelFeedNeedsARefOrASession(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"POST /v1/channel/actions/feed": {Body: `{"posts":[],"matched":0}`}})
	code := h.run("channel", "feed")
	if code != ExitUsage || len(h.fake.Writes) != 0 ||
		!strings.Contains(h.stderr.String(), "give --ref, --client-session or both") {
		t.Fatalf("exit %d, %d writes, stderr %q", code, len(h.fake.Writes), h.stderr)
	}
	h.mustRun("channel", "feed", "--client-session", "s-1")
	sent, err := io.ReadAll(h.fake.Writes[0].Body)
	if err != nil || strings.TrimSpace(string(sent)) != `{"clientSession":"s-1"}` {
		t.Errorf("sent %s, %v", sent, err)
	}
}

func TestMemoryStoreUpdateNotesWhatTheTableLeavesOut(t *testing.T) {
	const note = "-o json shows the admins"
	for flag, want := range map[string]bool{"-otable": true, "-q": false} {
		h := withStore(t, map[string]fakeapi.Canned{"PATCH /v1/memory-stores/" + storeID: {
			Body: `{"id":"` + storeID + `","name":"team-notes"}`}})
		h.mustRun("memory-stores", "update", "team-notes", "--hygiene", "REPORT", flag)
		if got := strings.Contains(h.stderr.String(), note); got != want {
			t.Errorf("%s: stderr %q", flag, h.stderr)
		}
	}
}

func TestOnlyTheFeedNotesTheSimilarPostCap(t *testing.T) {
	for verb, want := range map[string]bool{"feed": true, "inbox": false} {
		h := signedIn(t)
		canned(h, map[string]fakeapi.Canned{"POST /v1/channel/actions/" + verb: {Body: `{"posts":[],"matched":7}`}})
		h.mustRun("channel", verb, "--client-session", "s-1", "-o", "table")
		if got := strings.Contains(h.stderr.String(), "similar-meaning"); got != want {
			t.Errorf("%s: stderr %q", verb, h.stderr)
		}
	}
}
