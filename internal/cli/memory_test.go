package cli

import (
	"fmt"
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
