package cli

import (
	"strings"
	"testing"

	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

const (
	foreignKeyID = "2026332c4fb425deaef11f19e7aea8ca619c9a8"
	accountKeys  = `{"data":[{"id":"` + foreignKeyID + `","name":"deploy","fingerprint":"SHA256:aaa",` +
		`"ownerClass":"member","ownerName":"Jo","ownedByYou":false,"vmIds":["vm-1","vm-2"]},` +
		`{"id":"k2","name":"old","fingerprint":"SHA256:bbb","ownerClass":"outside","ownedByYou":true,"vmIds":["vm-3"]}]}`
)

// The account list prints every field of a key, and -q prints its id.
func TestAccountSSHKeyList(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"GET /v1/account/ssh-keys": {Body: accountKeys}})
	head, rows := table(h, "account", "ssh-keys", "list")
	if head != "ID NAME FINGERPRINT OWNER CLASS OWNER YOURS VMS" {
		t.Errorf("header %q", head)
	}
	want := "[[" + foreignKeyID + " deploy SHA256:aaa member Jo no vm-1, vm-2] [k2 old SHA256:bbb outside yes vm-3]]"
	if rows != want {
		t.Errorf("rows %s, want %s", rows, want)
	}
	h.mustRun("account", "ssh-keys", "list", "-q")
	if got := h.stdout.String(); got != foreignKeyID+"\nk2\n" {
		t.Errorf("-q printed %q", got)
	}
}

// detach looks SSH_KEY up among the VM's keys: another member's key is found by
// name or id, and the caller's same-named key that is not on the VM is left alone.
func TestDetachSSHKeyResolvesOnTheVM(t *testing.T) {
	onVM := `{"data":[{"id":"` + foreignKeyID + `","name":"laptop"},{"id":"k8","name":"twin"},{"id":"k9","name":"twin"}]}`
	for _, tc := range []struct {
		value, refusal string
	}{
		{value: "laptop"},
		{value: foreignKeyID},
		{value: "k1", refusal: `no SSH key with id or name "k1" on --vm web-1`},
		// A short id is still looked up on the VM.
		{value: "sshk_2222222222", refusal: `no SSH key with id or name "sshk_2222222222" on --vm web-1`},
		{value: "twin", refusal: `2 SSH keys on --vm web-1 have name "twin"; give the id instead`},
	} {
		h := signedIn(t)
		path := "/v1/vms/vm-1/ssh-keys/" + foreignKeyID
		canned(h, map[string]fakeapi.Canned{
			"GET /v1/vms/vm-1/ssh-keys": {Body: onVM},
			"DELETE " + path:            {Status: 204},
		})
		code := h.run("vms", "ssh-keys", "detach", tc.value, "--vm", "web-1", "--yes")
		if tc.refusal != "" {
			if code != ExitUsage || len(h.fake.Writes) != 0 {
				t.Errorf("%s: exit %d, writes %v", tc.value, code, h.fake.WriteURLs)
			}
			contains(t, h.stderr.String(), tc.refusal)
			continue
		}
		if code != ExitOK || len(h.fake.WriteURLs) != 1 || !strings.HasSuffix(h.fake.WriteURLs[0], path) {
			t.Errorf("%s: exit %d, writes %v, stderr %s", tc.value, code, h.fake.WriteURLs, h.stderr)
		}
	}
}

// A VM key list that fails stops the detach: the value is not sent as an id.
func TestDetachSSHKeyStopsWhenTheVMListFails(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"GET /v1/vms/vm-1/ssh-keys": {Status: 403}})
	if code := h.run("vms", "ssh-keys", "detach", "laptop", "--vm", "web-1", "--yes"); code == ExitOK || len(h.fake.Writes) != 0 {
		t.Errorf("exit %d, writes %v", code, h.fake.WriteURLs)
	}
}
