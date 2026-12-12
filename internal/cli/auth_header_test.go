package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	cloudafrica "github.com/CloudAfrica/cloudafrica-go"
)

func memoryScopes() []string { return []string{"read:ai-platform", "write:ai-platform"} }

func headerOf(t *testing.T, out string) string {
	t.Helper()
	var got map[string]string
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 1 {
		t.Fatalf("stdout is not one JSON header: %q (%v)", out, err)
	}
	return got["Authorization"]
}

func TestAuthHeaderPrintsTheStoredTokenWithoutRefreshing(t *testing.T) {
	h := newHarness(t)
	p := h.seed("memory", compute(), time.Now().Add(time.Hour))
	h.mustRun("auth", "header", "--profile", "memory")
	if got := headerOf(t, h.stdout.String()); got != "Bearer "+p.AccessToken {
		t.Errorf("header = %q, want the stored token", got)
	}
	if h.fake.RefreshCalls != 0 || len(h.fake.Authorizations) != 0 {
		t.Errorf("refreshes %d, authorizations %d", h.fake.RefreshCalls, len(h.fake.Authorizations))
	}
}

func TestAuthHeaderRefreshesAnExpiringTokenAndSavesIt(t *testing.T) {
	h := newHarness(t)
	old := h.seed("memory", compute(), time.Now().Add(30*time.Second))
	h.mustRun("auth", "header", "--profile", "memory", "-q")
	got := headerOf(t, h.stdout.String())
	if h.fake.RefreshCalls != 1 || got == "Bearer "+old.AccessToken {
		t.Fatalf("refresh calls %d, header %q: want one refresh and the new token", h.fake.RefreshCalls, got)
	}
	if p, _ := h.store.Load("memory"); got != "Bearer "+p.AccessToken {
		t.Errorf("printed %q but saved %q", got, p.AccessToken)
	}
}

func TestAuthHeaderOnAnEndedSessionPrintsNothingAndNamesLogin(t *testing.T) {
	h := newHarness(t)
	g := compute()
	h.seed("memory", g, time.Now().Add(-time.Minute))
	g.Revoked = true
	h.tty, h.stdin = true, "y\n" // a prompt would read this
	if code := h.run("auth", "header", "--profile", "memory"); code != ExitAuth {
		t.Fatalf("exit %d, want %d", code, ExitAuth)
	}
	if h.stdout.Len() != 0 {
		t.Errorf("stdout carries %q on failure", h.stdout)
	}
	if !strings.Contains(h.stderr.String(), "`ca auth login --profile memory`") {
		t.Errorf("stderr does not name the sign-in: %s", h.stderr)
	}
	if len(h.fake.Authorizations) != 0 || strings.Contains(h.stderr.String(), "[y/N]") {
		t.Errorf("it prompted or signed in: %d authorizations, %s", len(h.fake.Authorizations), h.stderr)
	}
}

func TestAuthHeaderNotSignedInAndExpiredWithoutRefreshNameLogin(t *testing.T) {
	h := newHarness(t)
	if code := h.run("auth", "header", "--profile", "memory"); code != ExitAuth || h.stdout.Len() != 0 ||
		!strings.Contains(h.stderr.String(), "ca auth login --profile memory") {
		t.Fatalf("not signed in: exit %d, stdout %q, stderr %s", code, h.stdout, h.stderr)
	}
	p := h.seed("old", compute(), time.Now().Add(-time.Minute))
	p.RefreshToken = ""
	if err := h.store.Save("old", p); err != nil {
		t.Fatal(err)
	}
	if code := h.run("auth", "header", "--profile", "old"); code != ExitAuth || h.stdout.Len() != 0 ||
		!strings.Contains(h.stderr.String(), "ca auth login --profile old") {
		t.Fatalf("expired, no refresh token: exit %d, stdout %q, stderr %s", code, h.stdout, h.stderr)
	}
}

func TestAuthHeaderEnvTokenAndFailedWrite(t *testing.T) {
	h := newHarness(t)
	h.env["CLOUDAFRICA_TOKEN"] = "cak_abc"
	h.mustRun("auth", "header")
	if got := headerOf(t, h.stdout.String()); got != "Bearer cak_abc" {
		t.Errorf("header = %q", got)
	}
	h.failStdout = true
	if code := h.run("auth", "header"); code == 0 {
		t.Error("a failed write of the header exited 0")
	}
}

func TestOnlyScopeSignInRequestsExactlyThoseAndKeepsThem(t *testing.T) {
	h := newHarness(t)
	h.mustRun("auth", "login", "--profile", "memory", "--only-scope", "read:ai-platform",
		"--only-scope", "write:ai-platform", "--only-scope", "read:ai-platform")
	if got := strings.Fields(h.fake.Authorizations[0].Get("scope")); !slices.Equal(got, memoryScopes()) {
		t.Errorf("first sign-in asked for %v, want exactly %v", got, memoryScopes())
	}
	p, _ := h.store.Load("memory")
	if !slices.Equal(p.OnlyScopes, memoryScopes()) || len(p.ExtraScopes) != 0 {
		t.Errorf("profile keeps only %v, extra %v", p.OnlyScopes, p.ExtraScopes)
	}
	h.mustRun("auth", "login", "--profile", "memory")
	if got := strings.Fields(h.fake.Authorizations[1].Get("scope")); !slices.Equal(got, memoryScopes()) {
		t.Errorf("a later sign-in asked for %v, want the limited set %v", got, memoryScopes())
	}
	if code := h.run("auth", "elevate", "--profile", "memory"); code == 0 || len(h.fake.Authorizations) != 2 {
		t.Errorf("elevate on a limited profile: exit %d, %d authorizations (it must not sign in with more scopes)", code, len(h.fake.Authorizations))
	}
}

func TestOnlyScopeRefusals(t *testing.T) {
	h := newHarness(t)
	h.seed("default", protected(), time.Now().Add(time.Hour))
	for name, args := range map[string][]string{
		"narrowing a full sign-in": {"auth", "login", "--only-scope", "read:ai-platform"},
		"no colon":                 {"auth", "login", "--profile", "m", "--only-scope", "nocolon"},
		"empty":                    {"auth", "login", "--profile", "m", "--only-scope", " "},
		"with --scope":             {"auth", "login", "--profile", "m", "--only-scope", "read:compute", "--scope", "write:billing"},
		"with --with-token":        {"auth", "login", "--profile", "m", "--with-token", "--only-scope", "read:compute"},
	} {
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("%s: exit %d, stderr %s", name, code, h.stderr)
		}
	}
	if h.run("auth", "login", "--profile", "m", "--with-token", "--only-scope", "read:compute"); !strings.Contains(h.stderr.String(), "--with-token cannot be used with --only-scope") {
		t.Errorf("--with-token with --only-scope: %s", h.stderr)
	}
	if code := h.run("auth", "login", "--profile", "m", "--device", "--only-scope", "protected:tokens"); code == 0 ||
		!strings.Contains(h.stderr.String(), "--no-device --only-scope protected:tokens") {
		t.Errorf("device sign-in with protected:tokens: exit %d, stderr %s", code, h.stderr)
	}
	if code := h.run("auth", "login", "--profile", "m", "--device", "--only-scope", "read:compute", "--only-scope", "protected:tokens"); code == 0 ||
		!strings.Contains(h.stderr.String(), "--no-device --only-scope read:compute --only-scope protected:tokens") {
		t.Errorf("the remedy drops a scope of the set: exit %d, stderr %s", code, h.stderr)
	}
	if len(h.fake.Authorizations) != 0 {
		t.Errorf("a refused sign-in reached the authorize endpoint %d times", len(h.fake.Authorizations))
	}
	if p, _ := h.store.Load("default"); len(p.OnlyScopes) != 0 || !strings.Contains(p.Scope, "write:compute") {
		t.Errorf("the everyday profile changed: %+v", p)
	}

	h.mustRun("auth", "login", "--profile", "m", "--only-scope", "read:compute")
	if code := h.run("auth", "login", "--profile", "m", "--scope", "write:billing"); code != ExitUsage ||
		!strings.Contains(h.stderr.String(), "limited") {
		t.Errorf("--scope on a limited profile: exit %d, stderr %s", code, h.stderr)
	}
	h.mustRun("auth", "login", "--profile", "m", "--only-scope", "read:network")
	if p, _ := h.store.Load("m"); !slices.Equal(p.OnlyScopes, []string{"read:network"}) {
		t.Errorf("--only-scope again did not replace the set: %v", p.OnlyScopes)
	}
}

func TestLimitedProfileNeverOffersToSignInAgainForAScope(t *testing.T) {
	h := newHarness(t)
	h.mustRun("auth", "login", "--profile", "m", "--only-scope", "read:compute", "--only-scope", "write:compute")
	h.tty, h.stdin = true, "y\ny\n"
	n := len(h.fake.Authorizations)
	code := h.run("--profile", "m", "vm", "delete", "vm-1", "--yes")
	if code != ExitStepUp {
		t.Fatalf("exit %d, want the step-up refusal %d: stderr %s", code, ExitStepUp, h.stderr)
	}
	if strings.Contains(h.stderr.String(), "[y/N]") || len(h.fake.Authorizations) != n {
		t.Errorf("offered a sign-in that cannot add the scope: %s", h.stderr)
	}
	for _, want := range []string{"Profile m is limited to read:compute write:compute", "--profile m", "--only-scope"} {
		if !strings.Contains(h.stderr.String(), want) {
			t.Errorf("hint lacks %q: %s", want, h.stderr)
		}
	}
	if strings.Contains(h.stderr.String(), "tick it on the consent page") {
		t.Errorf("hint still points at the consent page: %s", h.stderr)
	}
}

func TestAuthStatusShowsTheLimit(t *testing.T) {
	h := newHarness(t)
	h.mustRun("auth", "login", "--profile", "m", "--only-scope", "read:ai-platform")
	h.mustRun("auth", "status", "--profile", "m", "-o", "table")
	if !strings.Contains(h.stdout.String(), "Limited to") || !strings.Contains(h.stdout.String(), "read:ai-platform") {
		t.Errorf("status: %s", h.stdout)
	}
	h.mustRun("auth", "status", "--profile", "m", "-o", "json")
	if !strings.Contains(h.stdout.String(), `"onlyScopes"`) {
		t.Errorf("status json: %s", h.stdout)
	}
}

func TestAuthHeaderOnATokenProfile(t *testing.T) {
	h, secret := tokenHarness(t)
	seedTokenProfile(t, h, secret, time.Now().Add(time.Hour))
	h.mustRun("auth", "header", "--profile", "ci")
	if got := headerOf(t, h.stdout.String()); got != "Bearer "+secret {
		t.Errorf("header does not carry the stored token")
	}
	seedTokenProfile(t, h, secret, time.Now().Add(-time.Minute))
	if code := h.run("auth", "header", "--profile", "ci"); code != ExitAuth || strings.Contains(h.stdout.String(), secret) {
		t.Errorf("expired token profile: exit %d, stdout leaks %v", code, strings.Contains(h.stdout.String(), secret))
	}
}

func TestLimitedProfileElevateHintNamesTheLimit(t *testing.T) {
	h := newHarness(t)
	h.mustRun("auth", "login", "--profile", "m", "--only-scope", "read:compute")
	if code := h.run("auth", "elevate", "--profile", "m"); code == 0 ||
		!strings.Contains(h.stderr.String(), "Profile m is limited to read:compute") ||
		strings.Contains(h.stderr.String(), "tick the protected: scopes") {
		t.Errorf("elevate on a limited profile: exit %d, stderr %s", code, h.stderr)
	}
}

func TestLimitedCannotFix(t *testing.T) {
	refused := func(sc string) error {
		return &cloudafrica.APIError{Status: 403, Type: "https://x/insufficient-scope", Scope: sc}
	}
	notPaired := &cloudafrica.APIError{Status: 403, Type: "https://x/not-paired"}
	full := &session{}
	if full.limitedCannotFix(refused("protected:compute")) {
		t.Error("a full sign-in is never limited")
	}
	ltd := &session{onlyScopes: []string{"read:compute"}}
	if !ltd.limitedCannotFix(refused("protected:compute")) || ltd.limitedCannotFix(refused("read:compute")) {
		t.Error("a refused scope outside the set cannot be fixed; one inside it can")
	}
	if !ltd.limitedCannotFix(notPaired) || (&session{onlyScopes: []string{"protected:compute"}}).limitedCannotFix(notPaired) {
		t.Error("not-paired is fixable only when the set holds a protected: scope")
	}
}

func TestLimitedProfileWithProtectedScopeKeepsTheGenericHint(t *testing.T) {
	h := newHarness(t)
	h.mustRun("auth", "login", "--profile", "m", "--only-scope", "write:compute", "--only-scope", "read:compute",
		"--only-scope", "protected:compute")
	for _, tty := range []bool{false, true} {
		h.tty, h.stdin = tty, "n\n"
		h.run("--profile", "m", "vm", "delete", "vm-1", "--yes")
		if strings.Contains(h.stderr.String(), "signing in again cannot add a scope") {
			t.Errorf("tty=%v: the set holds protected:compute, so signing in again is the remedy: %s", tty, h.stderr)
		}
	}
}

func TestDeviceSignInOfAStoredLimitedSetNamesPlainNoDevice(t *testing.T) {
	h := newHarness(t)
	h.mustRun("auth", "login", "--profile", "m", "--only-scope", "read:compute")
	pm, _ := h.store.Load("m")
	pm.OnlyScopes = []string{"read:compute", "protected:tokens"}
	if err := h.store.Save("m", pm); err != nil {
		t.Fatal(err)
	}
	// A stored set needs no --only-scope again: plain --no-device reuses it.
	if code := h.run("auth", "login", "--profile", "m", "--device"); code == 0 ||
		!strings.Contains(h.stderr.String(), "`ca auth login --no-device --profile m`") ||
		strings.Contains(h.stderr.String(), "--only-scope") {
		t.Errorf("stored set, device: exit %d, stderr %s", code, h.stderr)
	}
}
