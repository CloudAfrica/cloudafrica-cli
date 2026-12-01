package cli

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

const createdToken = `{"id":"0b3f9d52","token":"cas_secret-value","details":{"id":"0b3f9d52","name":"ci"}}`

func tokensHarness(t *testing.T, body string) *harness {
	t.Helper()
	h := newHarness(t)
	h.seed("default", &fakeapi.Grant{Scopes: []string{"read:compute", "write:compute", "protected:tokens"}},
		time.Now().Add(time.Hour))
	h.fake.Require = map[string]string{"/v1/service-tokens": "protected:tokens"}
	h.fake.Canned = map[string]fakeapi.Canned{"POST /v1/service-tokens": {Status: 201, Body: body}}
	return h
}

func TestServiceTokenCreatePrintsOnlyTheSecretOnStdout(t *testing.T) {
	h := tokensHarness(t, createdToken)
	h.mustRun("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--scope", "write:compute",
		"--level", "operator", "--expires", "90d", "--project", "prj-1")
	if got := h.stdout.String(); got != "cas_secret-value\n" {
		t.Errorf("stdout = %q, want the secret alone", got)
	}
	if got := h.stderr.String(); !strings.Contains(got, "0b3f9d52") || strings.Contains(got, "cas_secret-value") {
		t.Errorf("stderr = %q, want the id and not the secret", got)
	}
	body := h.fake.Bodies[0]
	if body["name"] != "ci" || body["level"] != "operator" || body["projectId"] != "prj-1" {
		t.Errorf("body = %v", body)
	}
	if got, _ := body["scopes"].([]any); len(got) != 2 || got[0] != "read:compute" || got[1] != "write:compute" {
		t.Errorf("scopes = %v", got)
	}
	expiresAt, _ := body["expiresAt"].(string)
	at, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil || time.Until(at) < 89*24*time.Hour || time.Until(at) > 91*24*time.Hour {
		t.Errorf("expiresAt = %v (%v), want about 90 days away", body["expiresAt"], err)
	}
}

// The secret is the whole output: -o and -q do not change it.
func TestServiceTokenCreateIgnoresOutputFlags(t *testing.T) {
	for _, flag := range [][]string{{"-o", "json"}, {"-q"}} {
		h := tokensHarness(t, createdToken)
		h.mustRun(append([]string{"service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d"}, flag...)...)
		if got := h.stdout.String(); got != "cas_secret-value\n" {
			t.Errorf("%v: stdout = %q, want the secret alone", flag, got)
		}
	}
}

func TestServiceTokenCreateOmitsUnsetLevelAndProject(t *testing.T) {
	h := tokensHarness(t, createdToken)
	h.mustRun("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1h")
	for _, k := range []string{"level", "projectId"} {
		if _, ok := h.fake.Bodies[0][k]; ok {
			t.Errorf("%s sent though its flag was not given: %v", k, h.fake.Bodies[0])
		}
	}
}

func TestServiceTokenCreateRefusesBeforeAnyRequest(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no expiry":      {[]string{"--name", "ci", "--scope", "read:compute"}, "--expires is required"},
		"over the cap":   {[]string{"--name", "ci", "--scope", "read:compute", "--expires", "366d"}, "over the 365-day limit"},
		"hours over cap": {[]string{"--name", "ci", "--scope", "read:compute", "--expires", "8761h"}, "over the 365-day limit"},
		"past date":      {[]string{"--name", "ci", "--scope", "read:compute", "--expires", "2020-01-01T00:00:00Z"}, "in the past"},
		"bad level":      {[]string{"--name", "ci", "--scope", "read:compute", "--expires", "1d", "--level", "root"}, `--level "root" is not one of`},
		"no scope":       {[]string{"--name", "ci", "--expires", "1d"}, "scope"},
		"no name":        {[]string{"--scope", "read:compute", "--expires", "1d"}, "name"},
	} {
		t.Run(name, func(t *testing.T) {
			h := tokensHarness(t, createdToken)
			if code := h.run(append([]string{"service-tokens", "create"}, tc.args...)...); code != 2 {
				t.Errorf("exit %d, want 2 (usage)\nstderr: %s", code, h.stderr)
			}
			if !strings.Contains(h.stderr.String(), tc.want) {
				t.Errorf("stderr = %q, want it to contain %q", h.stderr, tc.want)
			}
			if len(h.fake.Bodies) != 0 || h.stdout.Len() != 0 {
				t.Errorf("a request or output went out: %v %q", h.fake.Bodies, h.stdout)
			}
		})
	}
}

// An API token cannot hold protected:tokens, so the refusal comes before the session and the
// remedy is the browser sign-in, not "use a token that has it".
func TestServiceTokenCreateRefusesAnEnvToken(t *testing.T) {
	for name, tok := range map[string]string{"set": "cak_test", "padded": "  cak_test  "} {
		t.Run(name, func(t *testing.T) {
			h := tokensHarness(t, createdToken)
			h.env["CLOUDAFRICA_TOKEN"] = tok
			code := h.run("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d")
			s := h.stderr.String()
			if code != 2 || !strings.Contains(s, "unset it and run `ca auth login --no-device --scope protected:tokens`") ||
				strings.Contains(s, "use a token that has it") {
				t.Errorf("exit %d, stderr %q", code, s)
			}
			if len(h.fake.Bodies) != 0 {
				t.Errorf("a request went out: %v", h.fake.Bodies)
			}
		})
	}
	h := tokensHarness(t, createdToken)
	h.env["CLOUDAFRICA_TOKEN"] = "  "
	h.mustRun("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d")
}

// A sign-in without protected:tokens is refused as a step-up, and the remedy names the browser sign-in.
func TestServiceTokenCreateWithoutProtectedTokensIsAStepUp(t *testing.T) {
	h := newHarness(t)
	h.seed("default", &fakeapi.Grant{Scopes: []string{"read:compute", "write:compute"}}, time.Now().Add(time.Hour))
	h.fake.Require = map[string]string{"/v1/service-tokens": "protected:tokens"}
	code := h.run("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d")
	if code != ExitStepUp {
		t.Errorf("exit %d, want %d; stderr %s", code, ExitStepUp, h.stderr)
	}
	if s := h.stderr.String(); !strings.Contains(s, "ca auth login --no-device --scope protected:tokens") {
		t.Errorf("stderr = %q, want the browser sign-in remedy", s)
	}
}

// The interactive re-login must use the browser even where the automatic choice is the device flow.
func TestServiceTokenCreateRelogsInWithTheBrowser(t *testing.T) {
	h := newHarness(t)
	h.seed("default", &fakeapi.Grant{Scopes: []string{"read:compute", "write:compute"}}, time.Now().Add(time.Hour))
	h.fake.Require = map[string]string{"/v1/service-tokens": "protected:tokens"}
	h.fake.Canned = map[string]fakeapi.Canned{"POST /v1/service-tokens": {Status: 201, Body: createdToken}}
	h.env["SSH_CONNECTION"] = "1 2 3 4"
	h.tty = true
	h.stdin = "y\n"
	h.mustRun("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d")
	if len(h.fake.DeviceAuthorizations) != 0 || len(h.fake.Authorizations) != 1 ||
		!strings.Contains(h.fake.Authorizations[0].Get("scope"), "protected:tokens") {
		t.Errorf("device %d, browser %d, want one browser authorization asking for protected:tokens",
			len(h.fake.DeviceAuthorizations), len(h.fake.Authorizations))
	}
}

func TestServiceTokenCreateResolvesAProjectName(t *testing.T) {
	h := tokensHarness(t, createdToken)
	h.fake.Canned["GET /v1/projects"] = fakeapi.Canned{Body: `{"data":[{"id":"prj-9","name":"Prod"}]}`}
	h.mustRun("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d", "--project", "Prod")
	if got := h.fake.Bodies[len(h.fake.Bodies)-1]["projectId"]; got != "prj-9" {
		t.Errorf("projectId = %v, want the resolved id prj-9", got)
	}
}

// The secret cannot be read again, so a failed write names the token to revoke.
func TestServiceTokenCreateFailsWhenTheSecretCannotBeWritten(t *testing.T) {
	h := tokensHarness(t, createdToken)
	h.failStdout = true
	code := h.run("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d")
	s := h.stderr.String()
	if code == ExitOK || !strings.Contains(s, "service-tokens revoke 0b3f9d52") || strings.Contains(s, "cas_secret-value") {
		t.Errorf("exit %d, stderr %q: want a failure naming `service-tokens revoke 0b3f9d52`, never the secret", code, s)
	}
}

func TestServiceTokenCreateWithoutASecretFails(t *testing.T) {
	h := tokensHarness(t, `{"id":"0b3f9d52","details":{"id":"0b3f9d52"}}`)
	code := h.run("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d")
	if code == 0 || h.stdout.Len() != 0 || !strings.Contains(h.stderr.String(), "without its secret") {
		t.Errorf("exit %d, stdout %q, stderr %q: want a failure that names the missing secret", code, h.stdout, h.stderr)
	}
}

func TestParseExpiry(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for in, want := range map[string]time.Time{
		"90d":                  now.Add(90 * 24 * time.Hour),
		"365d":                 now.Add(365 * 24 * time.Hour),
		"36h":                  now.Add(36 * time.Hour),
		"2027-03-01T00:00:00Z": time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC),
	} {
		if got, err := parseExpiry(in, now); err != nil || !got.Equal(want) {
			t.Errorf("parseExpiry(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "0d", "-1d", "d", "1.5d", "90m", "366d", "8761h", "2028-01-01T00:00:00Z", "2026-11-30T00:00:00Z", "tomorrow"} {
		if got, err := parseExpiry(in, now); err == nil {
			t.Errorf("parseExpiry(%q) = %v, want an error", in, got)
		}
	}
}

func TestDefaultSignInLeavesOutTheTokensScopes(t *testing.T) {
	for _, s := range defaultScopes {
		if strings.HasSuffix(s, ":tokens") {
			t.Errorf("defaultScopes holds %s: a default sign-in must not list or revoke service tokens", s)
		}
	}
}

// A device sign-in cannot hold protected:tokens (the server refuses it), so a
// request for it says to sign in on a machine with a browser, before any code
// is issued; a stored extra from an earlier browser sign-in is left out.
func TestDeviceSignInRefusesProtectedTokens(t *testing.T) {
	h := newHarness(t)
	code := h.run("auth", "login", "--device", "--scope", "protected:tokens", "--profile", "globex")
	if code == ExitOK || len(h.fake.DeviceAuthorizations) != 0 {
		t.Fatalf("exit %d, device requests %d, stderr %s", code, len(h.fake.DeviceAuthorizations), h.stderr)
	}
	if s := h.stderr.String(); !strings.Contains(s, "`ca auth login --no-device --scope protected:tokens --profile globex`") {
		t.Errorf("stderr = %s", s)
	}
}

// A browser sign-in is the one place protected:tokens can be asked for and kept.
func TestBrowserSignInKeepsProtectedTokens(t *testing.T) {
	h := newHarness(t)
	h.mustRun("auth", "login", "--no-device", "--scope", "protected:tokens")
	if got := h.fake.Authorizations[0].Get("scope"); !strings.Contains(got, "protected:tokens") {
		t.Errorf("authorize scope = %q, want protected:tokens", got)
	}
	if p, _ := h.store.Load("default"); !slices.Contains(p.ExtraScopes, "protected:tokens") {
		t.Errorf("ExtraScopes = %v, want protected:tokens kept", p.ExtraScopes)
	}
}

func TestDeviceSignInDropsAStoredProtectedTokens(t *testing.T) {
	h := signedIn(t)
	p, _ := h.store.Load("default")
	p.ExtraScopes = []string{"protected:tokens"}
	if err := h.store.Save("default", p); err != nil {
		t.Fatal(err)
	}
	h.mustRun("auth", "login", "--device")
	if got := h.fake.DeviceAuthorizations[0].Get("scope"); strings.Contains(got, "tokens") {
		t.Errorf("device scope = %q, want no tokens scope", got)
	}
	if s := h.stderr.String(); !strings.Contains(s, "Note: a device sign-in cannot hold protected:tokens") ||
		!strings.Contains(s, "`ca auth login --no-device --scope protected:tokens`") {
		t.Errorf("stderr = %q, want a note saying the scope was left out", s)
	}
	if p, _ := h.store.Load("default"); !slices.Contains(p.ExtraScopes, "protected:tokens") {
		t.Errorf("ExtraScopes = %v, want the stored choice kept for the next browser sign-in", p.ExtraScopes)
	}
}

func TestProtectedTokensHints(t *testing.T) {
	for name, tc := range map[string]struct {
		envToken bool
		want     []string
		not      []string
	}{
		"sign-in":   {false, []string{"`ca auth login --no-device --scope protected:tokens`"}, nil},
		"env token": {true, []string{"No API token can hold protected:tokens", "Unset CLOUDAFRICA_TOKEN"}, []string{"use a token that has it"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := scopeHint("protected:tokens", tc.envToken, true)
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("hint = %q, want %q", got, w)
				}
			}
			for _, w := range tc.not {
				if strings.Contains(got, w) {
					t.Errorf("hint = %q, must not say %q", got, w)
				}
			}
		})
	}
}

const notPairedBody = `{"type":"https://docs.cloudafrica.net/errors/not-paired","title":"Client not paired","status":403}`

// A not-paired refusal on a sign-in that holds protected:tokens must re-login in the browser: a device
// sign-in would replace the grant with one that lacks the scope.
func TestServiceTokenCreateNotPairedRelogsInWithTheBrowser(t *testing.T) {
	h := tokensHarness(t, notPairedBody)
	p, _ := h.store.Load("default")
	p.ExtraScopes = []string{"protected:tokens"}
	if err := h.store.Save("default", p); err != nil {
		t.Fatal(err)
	}
	h.fake.Canned["POST /v1/service-tokens"] = fakeapi.Canned{Status: 403, Body: notPairedBody}
	h.env["SSH_CONNECTION"] = "1 2 3 4"
	h.tty = true
	h.stdin = "y\n"
	h.run("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d")
	if len(h.fake.DeviceAuthorizations) != 0 || len(h.fake.Authorizations) != 1 ||
		!strings.Contains(h.fake.Authorizations[0].Get("scope"), "protected:tokens") {
		t.Errorf("device %d, browser %d, want one browser authorization asking for protected:tokens; stderr %s",
			len(h.fake.DeviceAuthorizations), len(h.fake.Authorizations), h.stderr)
	}
}

func TestElevateSignInKeepsProtectedTokensOverSSH(t *testing.T) {
	h := newHarness(t)
	g := &fakeapi.Grant{Scopes: append(slices.Clone(defaultScopes), "protected:tokens")}
	h.seed("default", g, time.Now().Add(time.Hour))
	h.env["SSH_CONNECTION"] = "1 2 3 4"
	h.tty = true
	h.run("auth", "elevate")
	if len(h.fake.DeviceAuthorizations) != 0 || len(h.fake.Authorizations) != 1 {
		t.Errorf("device %d, browser %d, want one browser authorization; stderr %s",
			len(h.fake.DeviceAuthorizations), len(h.fake.Authorizations), h.stderr)
	}
}

// A remedy names the profile it was run under.
func TestServiceTokenCreateRemediesNameTheProfile(t *testing.T) {
	for name, tc := range map[string]struct {
		body       string
		failStdout bool
		want       string
	}{
		"note":           {createdToken, false, "service-tokens revoke 0b3f9d52 --profile ci"},
		"write failed":   {createdToken, true, "service-tokens revoke 0b3f9d52 --profile ci"},
		"missing secret": {`{"id":"0b3f9d52","details":{"id":"0b3f9d52"}}`, false, "service-tokens revoke <id> --profile ci"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.seed("ci", &fakeapi.Grant{Scopes: []string{"read:compute", "protected:tokens"}}, time.Now().Add(time.Hour))
			h.fake.Require = map[string]string{"/v1/service-tokens": "protected:tokens"}
			h.fake.Canned = map[string]fakeapi.Canned{"POST /v1/service-tokens": {Status: 201, Body: tc.body}}
			h.failStdout = tc.failStdout
			h.run("--profile", "ci", "service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d")
			if !strings.Contains(h.stderr.String(), tc.want) {
				t.Errorf("stderr = %q, want it to contain %q", h.stderr, tc.want)
			}
		})
	}
}
