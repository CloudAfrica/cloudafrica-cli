package cli

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

func teamsHarness(t *testing.T) *harness {
	h := s3Harness(t)
	canned(h, map[string]fakeapi.Canned{
		"GET /v1/teams": {Body: `{"data":[
			{"id":"t-1","name":"platform","closed":true,"member":false},
			{"id":"t-2","name":"support","closed":false,"member":true}]}`},
		"POST /v1/teams": {Body: `{"id":"t-3","name":"new","closed":true,"member":false}`},
		"GET /v1/teams/t-1/members": {Body: `{"data":[
			{"id":"u-1","type":"person","displayName":"Jo B"},
			{"id":"tok-1","type":"serviceToken","displayName":"ci"}]}`},
		"POST /v1/teams/t-1/members":                {Status: 204},
		"POST /v1/teams/t-1/members/actions/remove": {Status: 204},
	})
	return h
}

func TestTeamReads(t *testing.T) {
	h := teamsHarness(t)
	head, rows := table(h, "teams", "list")
	if head != "ID NAME CLOSED MEMBER" || rows != "[[t-1 platform yes no] [t-2 support no yes]]" {
		t.Errorf("teams list %q %s", head, rows)
	}
	head, rows = table(h, "teams", "members", "list", "--team", "platform")
	if head != "ID TYPE NAME" || rows != "[[u-1 person Jo B] [tok-1 serviceToken ci]]" {
		t.Errorf("teams members list %q %s", head, rows)
	}
}

// Each write sends exactly the fields its flags name, to the team the name resolves to.
func TestTeamWrites(t *testing.T) {
	h := teamsHarness(t)
	for _, c := range []struct {
		args []string
		url  string
		body map[string]any
	}{
		{[]string{"teams", "create", "--name", "new", "--closed"}, "POST /v1/teams", map[string]any{"name": "new", "closed": true}},
		{[]string{"teams", "create", "--name", "new"}, "POST /v1/teams", map[string]any{"name": "new"}},
		{[]string{"teams", "members", "add", "--team", "platform", "--user", "u-1"}, "POST /v1/teams/t-1/members", map[string]any{"userId": "u-1"}},
		{[]string{"teams", "members", "add", "--team", "t-1", "--service-token", "tok-1"}, "POST /v1/teams/t-1/members", map[string]any{"serviceTokenId": "tok-1"}},
		{[]string{"teams", "members", "remove", "--team", "platform", "--user", "u-1"}, "POST /v1/teams/t-1/members/actions/remove", map[string]any{"userId": "u-1"}},
		{[]string{"teams", "members", "remove", "--team", "platform", "--service-token", "tok-1"}, "POST /v1/teams/t-1/members/actions/remove", map[string]any{"serviceTokenId": "tok-1"}},
	} {
		n := len(h.fake.WriteURLs)
		h.mustRun(append(c.args, "--yes")...)
		if got := h.fake.WriteURLs[n:]; !slices.Equal(got, []string{c.url}) {
			t.Errorf("%v wrote %v, want %s", c.args, got, c.url)
			continue
		}
		if got := h.fake.Bodies[n]; !maps.Equal(got, c.body) {
			t.Errorf("%v sent %v, want %v", c.args, got, c.body)
		}
	}
	n := len(h.fake.Bodies)
	h.mustRun("teams", "members", "add", "--team", "platform", "-d", `{"userId":"u-1"}`, "--yes")
	if got := h.fake.Bodies[n]; !maps.Equal(got, map[string]any{"userId": "u-1"}) {
		t.Errorf("--data sent %v", got)
	}
	h.stdout.Reset()
	h.mustRun("teams", "create", "--name", "new", "--yes", "-q")
	if got := h.stdout.String(); got != "t-3\n" {
		t.Errorf("teams create -q = %q, want t-3", got)
	}
}

func TestTeamWritesRefusedBeforeSending(t *testing.T) {
	h := teamsHarness(t)
	for _, c := range []struct {
		want string
		args []string
	}{
		{"--name is required", []string{"teams", "create", "--yes"}},
		{"--team is required", []string{"teams", "members", "add", "--user", "u-1", "--yes"}},
		{"give --user or --service-token\n", []string{"teams", "members", "add", "--team", "platform", "--yes"}},
		{"give --user or --service-token\n", []string{"teams", "members", "remove", "--team", "platform", "--yes"}},
		{"cannot be combined", []string{"teams", "members", "add", "--team", "platform", "--user", "u-1", "--service-token", "tok-1", "--yes"}},
		{"cannot be combined", []string{"teams", "members", "remove", "--team", "platform", "--user", "u-1", "--service-token", "tok-1", "--yes"}},
		{`no team with id or name "nope"`, []string{"teams", "members", "add", "--team", "nope", "--user", "u-1", "--yes"}},
		{"userId must be", []string{"teams", "members", "add", "--team", "platform", "--user", "", "--yes"}},
		{"userId must be", []string{"teams", "members", "remove", "--team", "platform", "--user", " ", "--yes"}},
		{"serviceTokenId must be", []string{"teams", "members", "remove", "--team", "platform", "--service-token", "", "--yes"}},
		{"userId must be", []string{"teams", "members", "remove", "--team", "platform", "-d", `{"userId":null}`, "--yes"}},
		{"userId must be", []string{"teams", "members", "add", "--team", "platform", "-d", `{"userId":5}`, "--yes"}},
		{"for one member", []string{"teams", "members", "remove", "--team", "platform", "-d", `{"userId":"u-1","serviceTokenId":"tok-1"}`, "--yes"}},
		{"for one member", []string{"teams", "members", "add", "--team", "platform", "-d", `{"serviceTokenId":"tok-1"}`, "--user", "u-1", "--yes"}},
		{"for one member", []string{"teams", "members", "remove", "--team", "platform", "-d", `{"other":"x"}`, "--yes"}},
		{"without --yes", []string{"teams", "create", "--name", "new"}},
		{"without --yes", []string{"teams", "members", "remove", "--team", "platform", "--user", "u-1"}},
	} {
		if code := h.run(c.args...); code != ExitUsage || len(h.fake.Writes) != 0 || !strings.Contains(h.stderr.String(), c.want) {
			t.Errorf("%v: exit %d, writes %d, want %q in\n%s", c.args, code, len(h.fake.Writes), c.want, h.stderr)
		}
	}
}

// The question names what is in the body, whichever way it was given.
func TestTeamQuestion(t *testing.T) {
	targets := []target{{given: "platform", id: "t-1", byName: true}}
	for _, c := range []struct{ op, field, want string }{
		{"createTeam", "name", `Create team "x-1"?`},
		{"addTeamMember", "userId", "Add x-1 to team platform (t-1)?"},
		{"addTeamMember", "serviceTokenId", "Add x-1 to team platform (t-1)?"},
		{"removeTeamMember", "userId", "Remove x-1 from team platform (t-1)?"},
		{"removeTeamMember", "serviceTokenId", "Remove x-1 from team platform (t-1)?"},
		{"createMember", "name", ""},
	} {
		if got := teamQuestion(c.op, map[string]any{c.field: "x-1"}, targets); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.op, c.field, got, c.want)
		}
	}
}

// Declining the question sends nothing, and the question names who would be removed.
func TestTeamMemberRemoveAsks(t *testing.T) {
	h := teamsHarness(t)
	h.tty, h.stdin = true, "n\n"
	if code := h.run("teams", "members", "remove", "--team", "platform", "--user", "u-1"); code == 0 || len(h.fake.Writes) != 0 {
		t.Errorf("exit %d, writes %d", code, len(h.fake.Writes))
	}
	if want := "Remove u-1 from team platform (t-1)?"; !strings.Contains(h.stderr.String(), want) {
		t.Errorf("no %q in\n%s", want, h.stderr)
	}
}
