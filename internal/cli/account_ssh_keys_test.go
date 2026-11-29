package cli

import (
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

// Another member's key is not in the caller's own key list, and detach still
// takes its id.
func TestDetachAnotherMembersSSHKeyByID(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"DELETE /v1/vms/vm-1/ssh-keys/" + foreignKeyID: {Status: 204}})
	h.mustRun("vms", "ssh-keys", "detach", foreignKeyID, "--vm", "web-1", "--yes")
	if len(h.fake.Writes) != 1 {
		t.Errorf("writes %v", h.fake.Writes)
	}
}
