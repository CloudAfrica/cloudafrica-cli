package cli

import (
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
	if got := body["scopes"].([]any); len(got) != 2 || got[0] != "read:compute" || got[1] != "write:compute" {
		t.Errorf("scopes = %v", got)
	}
	at, err := time.Parse(time.RFC3339, body["expiresAt"].(string))
	if err != nil || time.Until(at) < 89*24*time.Hour || time.Until(at) > 91*24*time.Hour {
		t.Errorf("expiresAt = %v (%v), want about 90 days away", body["expiresAt"], err)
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
	for name, args := range map[string][]string{
		"no expiry":      {"--name", "ci", "--scope", "read:compute"},
		"over the cap":   {"--name", "ci", "--scope", "read:compute", "--expires", "366d"},
		"hours over cap": {"--name", "ci", "--scope", "read:compute", "--expires", "8761h"},
		"past date":      {"--name", "ci", "--scope", "read:compute", "--expires", "2020-01-01T00:00:00Z"},
		"bad level":      {"--name", "ci", "--scope", "read:compute", "--expires", "1d", "--level", "root"},
		"no scope":       {"--name", "ci", "--expires", "1d"},
		"no name":        {"--scope", "read:compute", "--expires", "1d"},
	} {
		t.Run(name, func(t *testing.T) {
			h := tokensHarness(t, createdToken)
			if code := h.run(append([]string{"service-tokens", "create"}, args...)...); code != 2 {
				t.Errorf("exit %d, want 2 (usage)\nstderr: %s", code, h.stderr)
			}
			if len(h.fake.Bodies) != 0 || h.stdout.Len() != 0 {
				t.Errorf("a request or output went out: %v %q", h.fake.Bodies, h.stdout)
			}
		})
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
}
