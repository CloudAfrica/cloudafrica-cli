package cli

import (
	"fmt"
	"testing"

	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

// --tag is verbatim: a tag value may hold a comma, so only a repeated flag adds a
// second filter, and each one is sent as its own tag= key.
func TestVMListTagFilterKeepsCommas(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"GET /v1/vms": {Status: 200, Body: `{"data":[],"nextCursor":null}`}})
	h.mustRun("vm", "list", "--tag", "note=a,b", "--tag", "env", "-o", "json")
	if want := "GET /v1/vms?limit=200&tag=note%3Da%2Cb&tag=env"; !readURL(h, want) {
		t.Errorf("reads %v, want %s", h.fake.ReadURLs, want)
	}
	n := len(h.fake.ReadURLs)
	for _, v := range []string{"", " "} {
		if code := h.run("vm", "list", "--tag", v); code != ExitUsage || len(h.fake.ReadURLs) != n {
			t.Errorf("--tag %q: exit %d, reads %d", v, code, len(h.fake.ReadURLs)-n)
		}
	}
}

// tags set takes the VM as its argument and sends --data as the whole tag map.
func TestVMTagsSetSendsTheMap(t *testing.T) {
	const url = "PUT /v1/vms/vm-1/tags"
	for _, c := range []struct{ data, want string }{
		{`{"tags":{"env":"prod","note":"a,b"}}`, "map[tags:map[env:prod note:a,b]]"},
		{`{"tags":{}}`, "map[tags:map[]]"},
	} {
		h := signedIn(t)
		canned(h, map[string]fakeapi.Canned{url: {Status: 200, Body: `{"id":"vm-1","tags":{}}`}})
		h.mustRun("vm", "tags", "set", "vm-1", "--data", c.data, "-o", "json")
		if len(h.fake.Writes) != 1 || h.fake.Writes[0].Method+" "+h.fake.Writes[0].URL.Path != url {
			t.Fatalf("%s: writes %v", c.data, h.fake.Writes)
		}
		if got := fmt.Sprint(h.fake.Bodies[0]); got != c.want {
			t.Errorf("%s: body %s, want %s", c.data, got, c.want)
		}
	}
}

// The VM table shows its tags as sorted key=value pairs, so tags set prints what it set.
func TestVMTableShowsTags(t *testing.T) {
	h := signedIn(t)
	canned(h, map[string]fakeapi.Canned{"PUT /v1/vms/vm-1/tags": {Status: 200, Body: `{"id":"vm-1","name":"web-01","status":"running","tags":{"team":"web","env":"prod","note":"a,b"}}`}})
	head, rows := table(h, "vm", "tags", "set", "vm-1", "--data", `{"tags":{}}`)
	if head != "ID NAME STATUS VCPU RAM MIB DATACENTER PRIVATE IP PUBLIC IP TAGS" ||
		rows != "[[vm-1 web-01 running env=prod, note=a,b, team=web]]" {
		t.Errorf("tags set %q %s", head, rows)
	}
}
