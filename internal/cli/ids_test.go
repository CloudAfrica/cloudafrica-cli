package cli

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

// Each resource's pattern takes its own short ids and nothing else.
func TestResourceIDPatterns(t *testing.T) {
	prefixes := map[string]string{
		"bucket": "bkt", "bucket-key": "bkey", "cluster": "k8s", "member": "usr",
		"placement-group": "pg", "project": "prj", "ssh-key": "sshk", "support-ticket": "tkt",
		"team": "team", "vip": "vip", "vm": "vm", "vpc": "vpc",
	}
	for name := range genResources {
		if prefixes[name] == "" && name != "memory-store" {
			t.Errorf("resource %s has no prefix in this test", name)
		}
	}
	const code = "4ieopygwn6"
	for name, prefix := range prefixes {
		r, ok := genResources[name]
		if !ok || r.IDPattern == "" {
			t.Errorf("%s has no id pattern", name)
			continue
		}
		re := regexp.MustCompile(r.IDPattern)
		for _, id := range []string{prefix + "_" + code, prefix + "_23456789ak", prefix + "_mnopqrstuz"} {
			if !re.MatchString(id) {
				t.Errorf("%s refuses %s", name, id)
			}
		}
		for _, other := range []string{
			"web-01", code, "x" + prefix + "_" + code, prefix + "-" + code, "nope_" + code,
			prefix + "_" + code[1:], prefix + "_" + code + "2",
			prefix + "_4ieopygwn0", prefix + "_4ieopygwn1", prefix + "_4ieopygwnl", prefix + "_4IEOPYGWN6",
			"2026002abcdef0123456789abcdef0123456789",
		} {
			if re.MatchString(other) {
				t.Errorf("%s takes %q as an id", name, other)
			}
		}
	}
}

// A memory store's id is a UUID, not a short id.
func TestMemoryStoreIDPattern(t *testing.T) {
	re := regexp.MustCompile(genResources["memory-store"].IDPattern)
	const id = "0b9f4c1e-7a2d-4e53-9c1a-5f3d8e6b2a40"
	if !re.MatchString(id) {
		t.Errorf("refuses %s", id)
	}
	for _, other := range []string{"team-notes", id[1:], id + "0", "x" + id, strings.ReplaceAll(id, "-", "")} {
		if re.MatchString(other) {
			t.Errorf("takes %q as an id", other)
		}
	}
}

// A short id costs no list call, so it needs no read scope for the lookup.
func TestShortIDIsNotLookedUp(t *testing.T) {
	h := newHarness(t)
	h.seed("default", protected(), time.Now().Add(time.Hour))
	canned(h, map[string]fakeapi.Canned{
		"GET /v1/buckets/bkt_4ieopygwn6/usage": {Body: `{"bucketName":"logs-7f3a"}`},
	})
	before := len(h.fake.ElevationHeaders)
	h.mustRun("buckets", "usage", "bkt_4ieopygwn6", "-q")
	if n := len(h.fake.ElevationHeaders) - before; n != 1 {
		t.Errorf("a short id was looked up: %d requests", n)
	}
}

// The codes follow the API's derivation. The second starts with the alphabet's
// zero digit.
func TestShortAccountID(t *testing.T) {
	for long, want := range map[string]string{
		"2026001abcdef0123456789abcdef0123456789": "acc_9yu6ufjby4",
		"202600100000000000000000000000000000019": "acc_2z68g7kzdw",
		"acc_4ieopygwn6":                         "acc_4ieopygwn6",
		"acc-1":                                  "acc-1",
		"":                                       "",
		"2026198":                                "2026198",
		"2026001abcdef0123456789abcdef012345678": "2026001abcdef0123456789abcdef012345678",
		"2026001abcdef0123456789abcdef01234567890": "2026001abcdef0123456789abcdef01234567890",
		"2126001abcdef0123456789abcdef0123456789":  "2126001abcdef0123456789abcdef0123456789",
		"2026001ABCDEF0123456789ABCDEF0123456789":  "2026001ABCDEF0123456789ABCDEF0123456789",
	} {
		if got := shortAccountID(long); got != want {
			t.Errorf("shortAccountID(%q) = %q, want %q", long, got, want)
		}
	}
}

// A long account id given to --account is asked for by its short id.
func TestLoginSendsAShortIDForALongAccountFlag(t *testing.T) {
	h := newHarness(t)
	h.fake.AccountID = "acc_9yu6ufjby4"
	h.mustRun("auth", "login", "--account", " 2026001abcdef0123456789abcdef0123456789 ")
	if got := h.fake.Authorizations[0].Get("account"); got != "acc_9yu6ufjby4" {
		t.Errorf("asked for account %q", got)
	}
}

// A sign-in over a profile that holds a long account id asks for that account by
// its short id, stays in it, and saves the short id.
func TestLoginMovesAProfileOffALongAccountID(t *testing.T) {
	const long, short = "2026001abcdef0123456789abcdef0123456789", "acc_9yu6ufjby4"
	for _, tc := range []struct {
		name, session, saved string
		exit                 int
	}{
		{name: "same account", session: short, saved: short, exit: ExitOK},
		{name: "another account", session: "acc_2222222222", saved: long, exit: ExitAuth},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			p := h.seed("default", protected(), time.Now().Add(time.Hour))
			p.AccountID = long
			if err := h.store.Save("default", p); err != nil {
				t.Fatal(err)
			}
			h.fake.AccountID = tc.session
			if code := h.run("auth", "login"); code != tc.exit {
				t.Errorf("exit %d, want %d, stderr %s", code, tc.exit, h.stderr)
			}
			if got := h.fake.Authorizations[0].Get("account"); got != short {
				t.Errorf("asked for account %q, want %s", got, short)
			}
			got, err := h.store.Load("default")
			if err != nil {
				t.Fatal(err)
			}
			if got.AccountID != tc.saved {
				t.Errorf("saved account %q, want %q", got.AccountID, tc.saved)
			}
		})
	}
}
