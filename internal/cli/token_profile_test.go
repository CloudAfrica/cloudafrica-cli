package cli

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
)

const savedToken = `{"id":"0b3f9d52","token":"cak_saved-secret","details":{"id":"0b3f9d52","name":"ci"}}`

const tokenAccountBody = `{"accountId":"acc-9","accountName":"Initech","tokenId":"tok-7",` +
	`"scopes":["read:compute","write:compute"],"expiresAt":"2030-01-02T03:04:05Z"}`

// tokenHarness is a fake API that knows one live token and answers GET /v1/account for it.
func tokenHarness(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	secret, _ := h.fake.IssueRefresh(compute())
	h.fake.Canned = map[string]fakeapi.Canned{"GET /v1/account": {Body: tokenAccountBody}}
	return h, secret
}

func seedTokenProfile(t *testing.T, h *harness, secret string, expiry time.Time) {
	t.Helper()
	p := &profile.Profile{Endpoint: h.fake.URL, AccountID: "acc-9", AccountName: "Initech", Type: profile.TypeToken,
		AccessToken: secret, Expiry: expiry, TokenID: "tok-7", Scope: "read:compute"}
	if err := h.store.Save("ci", p); err != nil {
		t.Fatal(err)
	}
}

func TestWithTokenStoresATokenProfile(t *testing.T) {
	h, secret := tokenHarness(t)
	h.stdin = secret + "\n"
	h.mustRun("auth", "login", "--with-token", "--profile", "ci")
	p, err := h.store.Load("ci")
	if err != nil {
		t.Fatal(err)
	}
	if !p.IsToken() || p.AccessToken != secret || p.RefreshToken != "" || p.Endpoint != h.fake.URL {
		t.Errorf("profile = %+v", p)
	}
	if p.AccountID != "acc-9" || p.AccountName != "Initech" || p.TokenID != "tok-7" ||
		!p.Expiry.Equal(time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("account fields = %+v", p)
	}
	if h.stdout.Len() != 0 || strings.Contains(h.stderr.String(), secret) {
		t.Errorf("stdout = %q, stderr = %q: the secret must not be printed", h.stdout, h.stderr)
	}
	if fi, err := os.Stat(h.store.Path("ci")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("profile file mode = %v (%v), want 0600", fi, err)
	}
}

func TestWithTokenRefusesBadInputBeforeSaving(t *testing.T) {
	cases := []struct {
		name  string
		stdin string
		args  []string
		want  int
	}{
		{"empty stdin", "", []string{"--with-token"}, ExitUsage},
		{"two values", "a b", []string{"--with-token"}, ExitUsage},
		{"too long", strings.Repeat("a", maxTokenInput+1), []string{"--with-token"}, ExitUsage},
		{"rejected token", "bogus", []string{"--with-token"}, ExitAuth},
		{"with --scope", "x", []string{"--with-token", "--scope", "read:compute"}, ExitUsage},
		{"with --device", "x", []string{"--with-token", "--device"}, ExitUsage},
		{"with --account", "x", []string{"--with-token", "--account", "acc-1"}, ExitUsage},
		{"force without with-token", "", []string{"--force"}, ExitUsage},
	}
	for _, c := range cases {
		h, _ := tokenHarness(t)
		h.stdin = c.stdin
		if code := h.run(append([]string{"auth", "login", "--profile", "ci"}, c.args...)...); code != c.want {
			t.Errorf("%s: exit = %d, want %d\n%s", c.name, code, c.want, h.stderr)
		}
		if _, err := h.store.Load("ci"); err == nil {
			t.Errorf("%s: a profile was saved", c.name)
		}
	}
}

func TestWithTokenSavesNothingWhenTheAccountCannotBeChecked(t *testing.T) {
	cases := []struct {
		name   string
		canned fakeapi.Canned
		want   int
	}{
		{"server error", fakeapi.Canned{Status: 500, Body: `{"title":"boom"}`}, ExitAPI},
		{"empty answer", fakeapi.Canned{Status: 200}, ExitAPI},
	}
	for _, c := range cases {
		h, secret := tokenHarness(t)
		h.fake.Canned["GET /v1/account"] = c.canned
		h.stdin = secret
		if code := h.run("auth", "login", "--with-token", "--profile", "ci"); code != c.want {
			t.Errorf("%s: exit = %d, want %d\n%s", c.name, code, c.want, h.stderr)
		}
		if _, err := h.store.Load("ci"); err == nil {
			t.Errorf("%s: a profile was saved", c.name)
		}
		if strings.Contains(h.stderr.String(), secret) {
			t.Errorf("%s: stderr carries the secret: %q", c.name, h.stderr)
		}
	}
}

func TestWithTokenAcceptsTheLongestInputAndRefusesOneMore(t *testing.T) {
	h, _ := tokenHarness(t)
	h.stdin = strings.Repeat("a", maxTokenInput)
	if code := h.run("auth", "login", "--with-token", "--profile", "ci"); code != ExitAuth {
		t.Errorf("exit at the limit = %d, want %d (read, then refused by the API)\n%s", code, ExitAuth, h.stderr)
	}
}

func TestWithTokenReplacesOnlyWithForce(t *testing.T) {
	h, secret := tokenHarness(t)
	seedTokenProfile(t, h, "old-secret", time.Now().Add(time.Hour))
	h.stdin = secret
	if code := h.run("auth", "login", "--with-token", "--profile", "ci"); code != ExitAPI {
		t.Fatalf("exit = %d, want %d\n%s", code, ExitAPI, h.stderr)
	}
	if !strings.Contains(h.stderr.String(), "--force") {
		t.Errorf("stderr = %q, want the --force hint", h.stderr)
	}
	if p, _ := h.store.Load("ci"); p == nil || p.AccessToken != "old-secret" {
		t.Errorf("profile was replaced without --force: %+v", p)
	}
	h.stdin = secret
	h.mustRun("auth", "login", "--with-token", "--force", "--profile", "ci")
	if p, _ := h.store.Load("ci"); p == nil || p.AccessToken != secret {
		t.Errorf("profile = %+v, want the new token", p)
	}
}

func TestWithTokenRefusesAPlainHTTPEndpointBeforeSendingTheToken(t *testing.T) {
	h, secret := tokenHarness(t)
	h.env["CLOUDAFRICA_ENDPOINT"] = "http://api.example.com"
	h.stdin = secret
	if code := h.run("auth", "login", "--with-token", "--profile", "ci"); code != ExitUsage {
		t.Fatalf("exit = %d, want %d\n%s", code, ExitUsage, h.stderr)
	}
}

func TestTokenProfileSendsItsTokenWithoutRefreshing(t *testing.T) {
	h, secret := tokenHarness(t)
	h.fake.VMs = []map[string]any{{"id": "vm-1", "name": "a"}}
	seedTokenProfile(t, h, secret, time.Now().Add(time.Hour))
	h.mustRun("--profile", "ci", "vm", "list", "-q")
	if got := strings.TrimSpace(h.stdout.String()); got != "vm-1" {
		t.Errorf("stdout = %q", got)
	}
	if h.fake.RefreshCalls != 0 {
		t.Error("refreshed a token profile")
	}
}

func TestExpiredTokenProfileIsRefusedBeforeAnyRequest(t *testing.T) {
	h, secret := tokenHarness(t)
	seedTokenProfile(t, h, secret, time.Now().Add(-time.Minute))
	if code := h.run("--profile", "ci", "vm", "list"); code != ExitAuth {
		t.Fatalf("exit = %d, want %d\n%s", code, ExitAuth, h.stderr)
	}
	for _, want := range []string{`profile "ci"`, "expired", "auth login --with-token --force --profile ci"} {
		if !strings.Contains(h.stderr.String(), want) {
			t.Errorf("stderr = %q, want %q", h.stderr, want)
		}
	}
	if len(h.fake.ReadURLs) != 0 {
		t.Errorf("requests = %v, want none", h.fake.ReadURLs)
	}
}

func TestTokenProfileWithoutExpiryNeverExpires(t *testing.T) {
	h, secret := tokenHarness(t)
	h.fake.VMs = []map[string]any{{"id": "vm-1"}}
	seedTokenProfile(t, h, secret, time.Time{})
	h.mustRun("--profile", "ci", "vm", "list", "-q")
}

func TestRefusedTokenProfileHintsANewTokenNotASignIn(t *testing.T) {
	h, _ := tokenHarness(t)
	seedTokenProfile(t, h, "revoked-secret", time.Now().Add(time.Hour))
	h.tty = true
	h.stdin = "y\n"
	if code := h.run("--profile", "ci", "vm", "list"); code != ExitAuth {
		t.Fatalf("exit = %d, want %d\n%s", code, ExitAuth, h.stderr)
	}
	got := h.stderr.String()
	if !strings.Contains(got, "token in profile ci was refused") || strings.Contains(got, "CLOUDAFRICA_TOKEN") ||
		strings.Contains(got, "ca auth login\n") {
		t.Errorf("stderr = %q, want a new-token hint that names the profile", got)
	}
}

func TestTokenProfileNeverOffersASignInOnStepUp(t *testing.T) {
	h, secret := tokenHarness(t)
	h.fake.Require = map[string]string{"/v1/vms": "protected:compute"}
	seedTokenProfile(t, h, secret, time.Now().Add(time.Hour))
	h.tty = true
	h.stdin = "y\n"
	if code := h.run("--profile", "ci", "vm", "list"); code == 0 {
		t.Fatal("want a refusal")
	}
	if strings.Contains(h.stderr.String(), "Sign in again") || len(h.fake.Revoked) != 0 {
		t.Errorf("stderr = %q: a token profile must not offer to sign in", h.stderr)
	}
}

func TestAuthStatusOfATokenProfileNeverPrintsTheSecret(t *testing.T) {
	h, secret := tokenHarness(t)
	seedTokenProfile(t, h, secret, time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC))
	h.mustRun("--profile", "ci", "auth", "status", "-o", "json")
	got := h.stdout.String()
	for _, want := range []string{`"type": "token"`, `"tokenId": "tok-7"`, `"expiresAt": "2030-01-02T03:04:05Z"`, `"accountName": "Initech"`} {
		if !strings.Contains(got, want) {
			t.Errorf("status = %s, want %s", got, want)
		}
	}
	h.mustRun("--profile", "ci", "auth", "status", "-o", "table")
	if strings.Contains(got+h.stdout.String(), secret) {
		t.Error("status printed the secret")
	}
	if !strings.Contains(h.stdout.String(), "API token") {
		t.Errorf("table status = %q", h.stdout)
	}
}

func TestAuthListShowsTypeAndExpiryOfATokenProfile(t *testing.T) {
	h, secret := tokenHarness(t)
	h.seed("home", compute(), time.Now().Add(time.Hour))
	seedTokenProfile(t, h, secret, time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC))
	h.mustRun("auth", "list", "-o", "table")
	var ci, home string
	for _, line := range strings.Split(h.stdout.String(), "\n") {
		switch {
		case strings.Contains(line, " ci "):
			ci = line
		case strings.Contains(line, " home "):
			home = line
		}
	}
	if !strings.Contains(ci, "token") || !strings.Contains(ci, "2030-01-02T03:04:05Z") {
		t.Errorf("ci row = %q, want its type and expiry", ci)
	}
	if !strings.Contains(home, "sign-in") {
		t.Errorf("home row = %q, want sign-in", home)
	}
	if strings.Contains(h.stdout.String(), secret) {
		t.Error("list printed the secret")
	}
}

func TestLogoutOfATokenProfileDeletesItWithoutRevoking(t *testing.T) {
	h, secret := tokenHarness(t)
	seedTokenProfile(t, h, secret, time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC))
	h.mustRun("--profile", "ci", "auth", "logout")
	if _, err := h.store.Load("ci"); err == nil {
		t.Error("profile still present")
	}
	if len(h.fake.Revoked) != 0 {
		t.Errorf("revoked = %v, want no OAuth revoke for a token", h.fake.Revoked)
	}
	for _, want := range []string{"still valid until 2030-01-02T03:04:05Z", "service-tokens revoke tok-7"} {
		if !strings.Contains(h.stderr.String(), want) {
			t.Errorf("stderr = %q, want %q", h.stderr, want)
		}
	}
}

func TestSignInRefusesToReplaceATokenProfile(t *testing.T) {
	h, secret := tokenHarness(t)
	seedTokenProfile(t, h, secret, time.Now().Add(time.Hour))
	if code := h.run("auth", "login", "--profile", "ci"); code == 0 {
		t.Fatal("a sign-in replaced a token profile")
	}
	if p, _ := h.store.Load("ci"); p == nil || p.AccessToken != secret {
		t.Errorf("profile = %+v, want the token kept", p)
	}
}

func TestSignInRefusalCarriesTheTokensEndpointToANewProfile(t *testing.T) {
	h, secret := tokenHarness(t)
	delete(h.env, "CLOUDAFRICA_ENDPOINT")
	seedTokenProfile(t, h, secret, time.Now().Add(time.Hour))
	if code := h.run("auth", "login", "--profile", "ci"); code == 0 {
		t.Fatal("a sign-in replaced a token profile")
	}
	want := "CLOUDAFRICA_ENDPOINT=" + h.fake.URL + " ca auth login --profile <name>"
	if !strings.Contains(h.stderr.String(), want) {
		t.Errorf("stderr = %q, want the hint %q", h.stderr, want)
	}
}

func TestElevateRefusesATokenProfile(t *testing.T) {
	h, secret := tokenHarness(t)
	seedTokenProfile(t, h, secret, time.Now().Add(time.Hour))
	if code := h.run("--profile", "ci", "auth", "elevate"); code != ExitUsage {
		t.Fatalf("exit = %d, want %d\n%s", code, ExitUsage, h.stderr)
	}
	if p, _ := h.store.Load("ci"); p == nil || p.AccessToken != secret {
		t.Errorf("elevate replaced the token profile: %+v", p)
	}
}

func TestTokenProfileCannotCreateServiceTokens(t *testing.T) {
	h := tokensHarness(t, savedToken)
	secret, _ := h.fake.IssueRefresh(&fakeapi.Grant{Scopes: []string{"read:compute", "protected:tokens"}})
	seedTokenProfile(t, h, secret, time.Now().Add(time.Hour))
	if code := h.run("--profile", "ci", "service-tokens", "create", "--name", "x", "--scope", "read:compute",
		"--expires", "1d"); code != ExitUsage {
		t.Fatalf("exit = %d, want %d\n%s", code, ExitUsage, h.stderr)
	}
	if len(h.fake.WriteURLs) != 0 {
		t.Errorf("writes = %v, want none", h.fake.WriteURLs)
	}
}

func TestSaveProfileStoresTheTokenInsteadOfPrintingIt(t *testing.T) {
	h := tokensHarness(t, savedToken)
	h.fake.Canned["GET /v1/account"] = fakeapi.Canned{Body: tokenAccountBody}
	h.mustRun("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "90d",
		"--save-profile", "ci")
	if h.stdout.Len() != 0 || strings.Contains(h.stderr.String(), "cak_saved-secret") {
		t.Errorf("stdout = %q, stderr = %q: the secret must not be printed", h.stdout, h.stderr)
	}
	p, err := h.store.Load("ci")
	if err != nil {
		t.Fatal(err)
	}
	if !p.IsToken() || p.AccessToken != "cak_saved-secret" || p.TokenID != "0b3f9d52" || p.AccountName != "Initech" ||
		time.Until(p.Expiry) < 89*24*time.Hour || time.Until(p.Expiry) > 91*24*time.Hour {
		t.Errorf("profile = %+v", p)
	}
	if _, err := h.store.Load("default"); err != nil {
		t.Errorf("the sign-in profile was touched: %v", err)
	}
}

func TestSaveProfileSavesWhenTheAccountCannotBeRead(t *testing.T) {
	h := tokensHarness(t, savedToken)
	h.fake.Canned["GET /v1/account"] = fakeapi.Canned{Status: 500, Body: `{"title":"boom"}`}
	h.mustRun("service-tokens", "create", "--name", "ci", "--scope", "read:compute,write:compute", "--expires", "1d",
		"--save-profile", "ci")
	p, err := h.store.Load("ci")
	if err != nil || p.AccessToken != "cak_saved-secret" || p.TokenID != "0b3f9d52" || p.Scope != "read:compute write:compute" {
		t.Errorf("profile = %+v (%v), want the token kept with the create response's id, expiry and scopes", p, err)
	}
	if !strings.Contains(h.stderr.String(), "could not read the account") {
		t.Errorf("stderr = %q, want a warning", h.stderr)
	}
}

func TestSaveProfileRefusesBeforeCreatingAnything(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"existing profile", []string{"--save-profile", "default"}, ExitAPI},
		{"invalid name", []string{"--save-profile", "../x"}, ExitUsage},
		{"force alone", []string{"--force"}, ExitUsage},
		{"the profile signed in with, forced", []string{"--save-profile", "default", "--force"}, ExitUsage},
	}
	for _, c := range cases {
		h := tokensHarness(t, savedToken)
		args := append([]string{"service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d"}, c.args...)
		if code := h.run(args...); code != c.want {
			t.Errorf("%s: exit = %d, want %d\n%s", c.name, code, c.want, h.stderr)
		}
		if len(h.fake.WriteURLs) != 0 && c.name != "the profile signed in with, forced" {
			t.Errorf("%s: created a token before refusing: %v", c.name, h.fake.WriteURLs)
		}
		if p, err := h.store.Load("default"); err != nil || p.IsToken() {
			t.Errorf("%s: the sign-in profile was replaced: %+v (%v)", c.name, p, err)
		}
	}
}

func TestSaveProfileReplacesAnExistingProfileWithForce(t *testing.T) {
	h := tokensHarness(t, savedToken)
	seedTokenProfile(t, h, "old-secret", time.Now().Add(time.Hour))
	h.mustRun("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d",
		"--save-profile", "ci", "--force")
	if p, _ := h.store.Load("ci"); p == nil || p.AccessToken != "cak_saved-secret" {
		t.Errorf("profile = %+v", p)
	}
}

// The API shows the secret once: when the profile cannot be written, stdout is the only copy.
func TestSaveProfileFailureStillPrintsTheSecret(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root")
	}
	h := tokensHarness(t, savedToken)
	if err := os.Chmod(h.store.Dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(h.store.Dir, 0o700) })
	code := h.run("service-tokens", "create", "--name", "ci", "--scope", "read:compute", "--expires", "1d",
		"--save-profile", "ci")
	if code == 0 {
		t.Fatalf("want an error\n%s", h.stderr)
	}
	if got := h.stdout.String(); got != "cak_saved-secret\n" {
		t.Errorf("stdout = %q, want the secret, the only copy", got)
	}
}
