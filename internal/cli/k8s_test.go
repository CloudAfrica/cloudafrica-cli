package cli

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/fakeapi"
)

func elevated(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.seed("default", &fakeapi.Grant{Scopes: append([]string{}, defaultScopes...), Elevated: true}, time.Now().Add(time.Hour))
	return h
}

func cluster(id string, upgrade map[string]any) map[string]any {
	c := map[string]any{"id": id, "name": "prod", "state": "ACTIVE", "kubernetesVersion": "v1.33.1", "workers": 3}
	if upgrade != nil {
		c["upgrade"] = upgrade
	}
	return c
}

func targets(versions ...string) []any {
	out := []any{}
	for _, v := range versions {
		out = append(out, map[string]any{"kubernetes": v, "talos": "v1.10.0"})
	}
	return out
}

func TestK8sListShowsTheWorkersUpgradeState(t *testing.T) {
	h := signedIn(t)
	h.fake.Clusters = []map[string]any{
		cluster("k-1", map[string]any{"workers": map[string]any{"state": "UPGRADE_AVAILABLE"}}),
		cluster("k-2", nil),
		cluster("k-3", map[string]any{"workers": map[string]any{"state": "CURRENT"}}),
	}
	h.mustRun("k8s", "list", "-o", "table")
	lines := strings.Split(strings.TrimSpace(h.stdout.String()), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], "UPGRADE") {
		t.Fatalf("stdout:\n%s", h.stdout)
	}
	for i, want := range []string{"UPGRADE_AVAILABLE", "-", "CURRENT"} {
		if f := strings.Fields(lines[i+1]); f[len(f)-1] != want {
			t.Errorf("row %d = %q, want UPGRADE %s", i+1, lines[i+1], want)
		}
	}
	h.mustRun("kubernetes", "list", "-q")
	if got := strings.Fields(h.stdout.String()); strings.Join(got, ",") != "k-1,k-2,k-3" {
		t.Errorf("alias ids = %v", got)
	}
}

func TestK8sGetPrintsTheDetailObject(t *testing.T) {
	h := signedIn(t)
	c := cluster("k-1", map[string]any{
		"controlPlane":            map[string]any{"state": "DEADLINE", "deadline": "2026-12-31"},
		"workers":                 map[string]any{"state": "UPGRADE_AVAILABLE"},
		"workerKubernetesVersion": "v1.32.4", "workerTalosVersion": "v1.9.5", "workerTargets": targets("v1.33.1"),
	})
	c["nodes"] = []any{
		map[string]any{"name": "w-1", "status": "running", "ready": true, "privateIp": "10.0.0.5"},
		map[string]any{"name": "w-2", "status": "running", "ready": false, "privateIp": "10.0.0.6"},
	}
	h.fake.Clusters = []map[string]any{c}
	h.mustRun("k8s", "get", "k-1", "-o", "json")
	var got map[string]any
	if err := json.Unmarshal(h.stdout.Bytes(), &got); err != nil || got["cluster"] == nil || got["nodes"] == nil {
		t.Fatalf("json = %s (%v)", h.stdout, err)
	}
	h.mustRun("k8s", "get", "k-1", "-o", "table")
	for _, want := range []string{"v1.33.1 DEADLINE (deadline 2026-12-31)", "v1.32.4 (Talos v1.9.5) UPGRADE_AVAILABLE",
		"v1.33.1 (Talos v1.10.0)", "running  ready  10.0.0.5", "running  not ready  10.0.0.6"} {
		if !strings.Contains(h.stdout.String(), want) {
			t.Errorf("table lacks %q:\n%s", want, h.stdout)
		}
	}
}

func TestK8sGetWithoutUpgradeOrTargets(t *testing.T) {
	h := signedIn(t)
	h.fake.Clusters = []map[string]any{cluster("k-1", nil), cluster("k-2", map[string]any{
		"workerTargets":      []any{},
		"controlPlaneWindow": map[string]any{"start": "2027-01-01", "end": "2027-01-15", "kubernetes": "v1.34.0"},
	})}
	h.mustRun("k8s", "get", "k-1", "-o", "table")
	if !strings.Contains(h.stdout.String(), "status unavailable") || strings.Contains(h.stdout.String(), "Worker targets") {
		t.Errorf("k-1:\n%s", h.stdout)
	}
	h.mustRun("k8s", "get", "k-2", "-o", "table")
	if !regexp.MustCompile(`(?m)^Worker targets +-$`).MatchString(h.stdout.String()) ||
		!strings.Contains(h.stdout.String(), "2027-01-01 to 2027-01-15, v1.34.0") {
		t.Errorf("k-2:\n%s", h.stdout)
	}
}

func TestUpgradeWorkersTakesTheNewestTarget(t *testing.T) {
	h := elevated(t)
	h.fake.Clusters = []map[string]any{cluster("k-1", map[string]any{"workerTargets": targets("v1.32.5", "v1.33.1")})}
	h.mustRun("k8s", "upgrade-workers", "k-1", "-q")
	if len(h.fake.WriteURLs) != 1 || h.fake.WriteURLs[0] != "POST /v1/kubernetes/clusters/k-1/actions/upgrade-workers" ||
		h.fake.Bodies[0]["targetKubernetes"] != "v1.33.1" {
		t.Fatalf("writes %v bodies %v", h.fake.WriteURLs, h.fake.Bodies)
	}
	if got := strings.TrimSpace(h.stdout.String()); got != "op/upgrade-k-1" {
		t.Errorf("stdout = %q", got)
	}
}

func TestUpgradeWorkersSkipsATargetWithNoVersion(t *testing.T) {
	h := elevated(t)
	h.fake.Clusters = []map[string]any{cluster("k-1", map[string]any{
		"workerTargets": append(targets("v1.32.5"), map[string]any{"talos": "v1.10.0"})})}
	h.mustRun("k8s", "upgrade-workers", "k-1", "-q")
	if len(h.fake.Bodies) != 1 || h.fake.Bodies[0]["targetKubernetes"] != "v1.32.5" {
		t.Errorf("bodies %v", h.fake.Bodies)
	}
}

func TestUpgradeWorkersWithNoTarget(t *testing.T) {
	for name, c := range map[string]struct {
		upgrade map[string]any
		code    int
		stderr  string
	}{
		"current": {map[string]any{"workers": map[string]any{"state": "CURRENT"}, "workerTargets": []any{}}, ExitOK,
			"workers are current"},
		"deadline, no target": {map[string]any{"workers": map[string]any{"state": "DEADLINE", "deadline": "2027-01-15"}},
			ExitOK, "workers: DEADLINE (deadline 2027-01-15); there is no worker target yet"},
		"upgrade available, no target": {map[string]any{"workerKubernetesVersion": "v1.32.4",
			"workers": map[string]any{"state": "UPGRADE_AVAILABLE"}}, ExitOK,
			"workers: v1.32.4 UPGRADE_AVAILABLE; there is no worker target yet"},
		"unknown": {map[string]any{"workers": map[string]any{"state": "UNKNOWN"}}, ExitAPI,
			"workers: UNKNOWN; there is no worker target; `ca k8s get k-1`"},
		"unsupported": {map[string]any{"workers": map[string]any{"state": "UNSUPPORTED"}}, ExitAPI,
			"workers: UNSUPPORTED; there is no worker target; `ca k8s get k-1`"},
		"no workers state": {map[string]any{"workers": map[string]any{}}, ExitAPI,
			"workers: -; there is no worker target; `ca k8s get k-1`"},
		"no workers":  {map[string]any{}, ExitAPI, "workers: -; there is no worker target; `ca k8s get k-1`"},
		"unavailable": {nil, ExitAPI, "upgrade status is unavailable; try again"},
	} {
		t.Run(name, func(t *testing.T) {
			h := elevated(t)
			h.fake.Clusters = []map[string]any{cluster("k-1", c.upgrade)}
			code := h.run("k8s", "upgrade-workers", "k-1", "--no-wait")
			if code != c.code || len(h.fake.Writes) != 0 || !strings.Contains(h.stderr.String(), c.stderr) {
				t.Errorf("exit %d (want %d), writes %d, stderr %q", code, c.code, len(h.fake.Writes), h.stderr)
			}
			if h.stdout.Len() != 0 || strings.Contains(h.stderr.String(), "platform") {
				t.Errorf("stdout = %q, stderr %q", h.stdout, h.stderr)
			}
		})
	}
}

func TestUpgradeWorkersWaitWithNoTarget(t *testing.T) {
	for state, code := range map[string]int{"DEADLINE": ExitAPI, "UPGRADE_AVAILABLE": ExitAPI, "CURRENT": ExitOK} {
		h := elevated(t)
		h.fake.Clusters = []map[string]any{cluster("k-1", map[string]any{"workers": map[string]any{"state": state}})}
		if got := h.run("k8s", "upgrade-workers", "k-1"); got != code || len(h.fake.Writes) != 0 ||
			(code == ExitAPI) != strings.Contains(h.stderr.String(), "nothing to wait for") {
			t.Errorf("%s: exit %d (want %d), writes %d, stderr %q", state, got, code, len(h.fake.Writes), h.stderr)
		}
	}
}

func TestUpgradeWorkersWaitsUpTo30Minutes(t *testing.T) {
	a := &App{}
	if got := a.k8sUpgradeWorkers().Flags().Lookup("timeout").DefValue; got != "30m0s" {
		t.Errorf("--timeout default = %s", got)
	}
}

func TestUpgradeWorkersVersionGetsItsV(t *testing.T) {
	for _, v := range []string{"1.37.2", "v1.37.2"} {
		h := elevated(t)
		h.mustRun("k8s", "upgrade-workers", "k-1", "--version", v, "-q")
		if len(h.fake.Bodies) != 1 || h.fake.Bodies[0]["targetKubernetes"] != "v1.37.2" {
			t.Errorf("--version %s: bodies %v", v, h.fake.Bodies)
		}
	}
}

func TestUpgradeWorkersPrintsTheConflictReason(t *testing.T) {
	h := elevated(t)
	h.fake.UpgradeConflict = "Another change is running on this cluster."
	if code := h.run("k8s", "upgrade-workers", "k-1", "--version", "v1.33.1"); code != ExitAPI ||
		!strings.Contains(h.stderr.String(), "Another change is running on this cluster.") {
		t.Errorf("exit %d, stderr %q", code, h.stderr)
	}
}

func TestUpgradeWorkersNotPairedExits5(t *testing.T) {
	h := newHarness(t)
	h.seed("default", protected(), time.Now().Add(time.Hour))
	if code := h.run("k8s", "upgrade-workers", "k-1", "--version", "v1.33.1"); code != ExitStepUp ||
		!strings.Contains(h.stderr.String(), "ca auth login") {
		t.Errorf("exit %d, stderr %q", code, h.stderr)
	}
}

func TestUpgradeWorkersWithNoOperationToFollow(t *testing.T) {
	for _, c := range []struct {
		wait bool
		code int
		want string
	}{
		{false, ExitOK, "There is no operation to follow; `ca k8s get k-1`"},
		{true, ExitAPI, "there is no operation to wait for; `ca k8s get k-1`"},
	} {
		h := elevated(t)
		h.fake.UpgradeNoOperation = true
		args := []string{"k8s", "upgrade-workers", "k-1", "--version", "v1.33.1"}
		if !c.wait {
			args = append(args, "--no-wait")
		}
		if code := h.run(args...); code != c.code || !strings.Contains(h.stderr.String(), c.want) ||
			len(h.fake.Writes) != 1 {
			t.Errorf("--wait=%v: exit %d (want %d), writes %d, stderr %q", c.wait, code, c.code, len(h.fake.Writes), h.stderr)
		}
	}
}

func TestUpgradeWorkersReadsTheOperationFromLocation(t *testing.T) {
	h := elevated(t)
	h.fake.OmitOperationID = true
	h.mustRun("k8s", "upgrade-workers", "k-1", "--version", "v1.33.1", "--no-wait", "-q")
	if got := strings.TrimSpace(h.stdout.String()); got != "op/upgrade-k-1" {
		t.Errorf("stdout = %q", got)
	}
}

func TestUpgradeWorkersWaits(t *testing.T) {
	h := elevated(t)
	h.fake.OpStates["op/upgrade-k-1"] = []string{"running", "complete"}
	h.mustRun("k8s", "upgrade-workers", "k-1", "--version", "v1.33.1", "-o", "json")
	if !strings.Contains(h.stdout.String(), `"complete"`) {
		t.Errorf("stdout = %s", h.stdout)
	}
}

func TestK8sCreateSendsEveryFlagInTheBody(t *testing.T) {
	h := signedIn(t)
	h.mustRun("k8s", "create", "--name", "prod", "--vpc-id", "vpc-1", "--datacenter", "jhb",
		"--worker-count", "3", "--worker-vcpu", "4", "--worker-ram-gib", "8", "--worker-data-disk-gib", "100", "-o", "json")
	want := map[string]any{
		"name": "prod", "vpcId": "vpc-1", "datacenter": "jhb",
		"workerCount": 3.0, "workerVcpu": 4.0, "workerRamGib": 8.0, "workerDataDiskGib": 100.0,
	}
	if h.fake.WriteURLs[0] != "POST /v1/kubernetes/clusters" || !reflect.DeepEqual(h.fake.Bodies[0], want) {
		t.Errorf("%s %v, want POST /v1/kubernetes/clusters %v", h.fake.WriteURLs[0], h.fake.Bodies[0], want)
	}
	if !strings.Contains(h.stdout.String(), `"PROVISIONING"`) {
		t.Errorf("stdout = %s", h.stdout)
	}
}

func TestK8sCreateRefusesAMissingRequiredFlag(t *testing.T) {
	h := signedIn(t)
	if code := h.run("k8s", "create", "--name", "prod"); code != ExitUsage || len(h.fake.Writes) != 0 {
		t.Errorf("exit %d, writes %d, stderr %q", code, len(h.fake.Writes), h.stderr)
	}
}

func TestK8sDeleteWaitsForTheDestroy(t *testing.T) {
	h := elevated(t)
	h.fake.Clusters = []map[string]any{cluster("k-1", nil)}
	h.mustRun("k8s", "delete", "k-1", "--yes", "-o", "json")
	if len(h.fake.WriteURLs) != 1 || h.fake.WriteURLs[0] != "DELETE /v1/kubernetes/clusters/k-1" {
		t.Fatalf("writes %v", h.fake.WriteURLs)
	}
	if !strings.Contains(h.stdout.String(), `"complete"`) {
		t.Errorf("stdout = %s", h.stdout)
	}
}

func TestK8sScaleResolvesTheClusterName(t *testing.T) {
	h := signedIn(t)
	h.fake.Clusters = []map[string]any{cluster("k-1", nil)}
	h.fake.Clusters[0]["name"] = "prod"
	h.mustRun("k8s", "scale", "prod", "--worker-count", "5", "--no-wait", "-q")
	if h.fake.WriteURLs[0] != "POST /v1/kubernetes/clusters/k-1/actions/scale" ||
		h.fake.Bodies[0]["workerCount"] != 5.0 {
		t.Errorf("%s %v", h.fake.WriteURLs[0], h.fake.Bodies[0])
	}
	if got := strings.TrimSpace(h.stdout.String()); got != "op/scale-k-1" {
		t.Errorf("stdout = %q", got)
	}
}

func TestK8sScaleRefusesAnUnknownClusterName(t *testing.T) {
	h := signedIn(t)
	h.fake.Clusters = []map[string]any{cluster("k-1", nil)}
	h.fake.Clusters[0]["name"] = "prod"
	if code := h.run("k8s", "scale", "staging", "--worker-count", "5", "--no-wait"); code != ExitUsage ||
		len(h.fake.Writes) != 0 {
		t.Errorf("exit %d, writes %d, stderr %q", code, len(h.fake.Writes), h.stderr)
	}
}

func TestK8sProtectedActionsSendTheirFlagsAndNeedPairing(t *testing.T) {
	for _, c := range []struct {
		args []string
		url  string
		body map[string]any
	}{
		{[]string{"resize", "k-1", "--vcpu", "8", "--ram-gib", "16", "--yes"},
			"POST /v1/kubernetes/clusters/k-1/actions/resize", map[string]any{"vcpu": 8.0, "ramGib": 16.0}},
		{[]string{"resize", "k-1", "--vcpu", "8", "--ram-gib", "16", "--restart-after=false", "--yes"},
			"POST /v1/kubernetes/clusters/k-1/actions/resize",
			map[string]any{"vcpu": 8.0, "ramGib": 16.0, "restartAfter": false}},
		{[]string{"grow-storage", "k-1", "--data-disk-gib", "200", "--yes"},
			"POST /v1/kubernetes/clusters/k-1/actions/grow-storage", map[string]any{"dataDiskGib": 200.0}},
		{[]string{"restart-nodes", "k-1", "--yes"}, "POST /v1/kubernetes/clusters/k-1/actions/restart-nodes",
			nil},
	} {
		h := elevated(t)
		h.fake.Clusters = []map[string]any{cluster("k-1", nil)}
		h.mustRun(append([]string{"k8s"}, c.args...)...)
		if h.fake.WriteURLs[0] != c.url {
			t.Errorf("%v: wrote %s, want %s", c.args, h.fake.WriteURLs[0], c.url)
		}
		if c.body == nil {
			if h.fake.Bodies[0] != nil {
				t.Errorf("%v: body %v, want none", c.args, h.fake.Bodies[0])
			}
			continue
		}
		if !reflect.DeepEqual(h.fake.Bodies[0], c.body) {
			t.Errorf("%v: body %v, want %v", c.args, h.fake.Bodies[0], c.body)
		}
	}
	h := signedIn(t)
	h.fake.Clusters = []map[string]any{cluster("k-1", nil)}
	if code := h.run("k8s", "resize", "k-1", "--vcpu", "8", "--ram-gib", "16", "--yes"); code != ExitStepUp ||
		len(h.fake.Writes) != 1 {
		t.Errorf("unpaired: exit %d, writes %d, stderr %q", code, len(h.fake.Writes), h.stderr)
	}
}

// The four destructive commands ask before acting: --yes off a terminal is a
// usage error, and a terminal decline stops the run.
func TestK8sDestructiveActionsNeedConfirm(t *testing.T) {
	for _, c := range []struct {
		args []string
		url  string
	}{
		{[]string{"delete", "k-1"}, "DELETE /v1/kubernetes/clusters/k-1"},
		{[]string{"resize", "k-1", "--vcpu", "8", "--ram-gib", "16"},
			"POST /v1/kubernetes/clusters/k-1/actions/resize"},
		{[]string{"grow-storage", "k-1", "--data-disk-gib", "200"},
			"POST /v1/kubernetes/clusters/k-1/actions/grow-storage"},
		{[]string{"restart-nodes", "k-1"}, "POST /v1/kubernetes/clusters/k-1/actions/restart-nodes"},
	} {
		off := elevated(t)
		off.fake.Clusters = []map[string]any{cluster("k-1", nil)}
		if code := off.run(append([]string{"k8s"}, c.args...)...); code != ExitUsage || len(off.fake.Writes) != 0 {
			t.Errorf("%v off a terminal: exit %d (want %d), writes %d", c.args, code, ExitUsage, len(off.fake.Writes))
		}
		if !strings.Contains(off.stderr.String(), "--yes") {
			t.Errorf("%v off a terminal stderr = %q", c.args, off.stderr)
		}
		h := elevated(t)
		h.fake.Clusters = []map[string]any{cluster("k-1", nil)}
		h.tty = true
		h.stdin = "n\n"
		if code := h.run(append([]string{"k8s"}, c.args...)...); code != ExitAPI || len(h.fake.Writes) != 0 {
			t.Errorf("%v declined: exit %d (want %d), writes %d", c.args, code, ExitAPI, len(h.fake.Writes))
		}
		if !strings.Contains(h.stderr.String(), "[y/N]") || !strings.Contains(h.stderr.String(), "cancelled") {
			t.Errorf("%v declined stderr = %q", c.args, h.stderr)
		}
	}
}

func TestK8sProtectedActionsNotPairedExit5(t *testing.T) {
	h := newHarness(t)
	h.seed("default", protected(), time.Now().Add(time.Hour))
	h.fake.Clusters = []map[string]any{cluster("k-1", nil)}
	if code := h.run("k8s", "resize", "k-1", "--vcpu", "8", "--ram-gib", "16", "--yes"); code != ExitStepUp {
		t.Fatalf("exit %d (want %d), stderr %q", code, ExitStepUp, h.stderr)
	}
	if !strings.Contains(h.stderr.String(), "not-paired") {
		t.Errorf("stderr = %q", h.stderr)
	}
}

func TestK8sNodeMetricsPrintsTheSeries(t *testing.T) {
	h := signedIn(t)
	h.fake.Clusters = []map[string]any{cluster("k-1", nil)}
	h.mustRun("k8s", "node-metrics", "vm-1", "--cluster", "k-1", "--metric", "cpu", "-o", "table")
	out := h.stdout.String()
	if !strings.Contains(out, "TIME") || !strings.Contains(out, "VALUE") ||
		!regexp.MustCompile(`(?m)^.*\b12\.5\b.*$`).MatchString(out) ||
		!regexp.MustCompile(`(?m)^.*\b13(?:\.0+)?\b.*$`).MatchString(out) {
		t.Errorf("stdout:\n%s", out)
	}
	if len(h.fake.ReadURLs) != 2 || h.fake.ReadURLs[0] != "GET /v1/kubernetes/clusters?limit=200" ||
		h.fake.ReadURLs[1] != "GET /v1/kubernetes/clusters/k-1/nodes/vm-1/metrics/cpu" {
		t.Errorf("reads %v", h.fake.ReadURLs)
	}
	h.mustRun("k8s", "node-metrics", "vm-1", "--cluster", "k-1", "--metric", "memory", "--range", "24h", "-o", "json")
	if !strings.Contains(h.stdout.String(), `"unavailable": true`) {
		t.Errorf("stdout = %s", h.stdout)
	}
	if len(h.fake.ReadURLs) != 4 || h.fake.ReadURLs[3] != "GET /v1/kubernetes/clusters/k-1/nodes/vm-1/metrics/memory?range=24h" {
		t.Errorf("reads %v", h.fake.ReadURLs)
	}
	// An unreadable series is an answer: no data rows, and a stderr line that says so.
	h.stdout.Reset()
	h.stderr.Reset()
	h.mustRun("k8s", "node-metrics", "vm-1", "--cluster", "k-1", "--metric", "memory", "-o", "table")
	if len(strings.Fields(h.stdout.String())) > 2 || !strings.Contains(h.stderr.String(), "cannot be read now") {
		t.Errorf("stdout:\n%s\nstderr:\n%s", h.stdout, h.stderr)
	}
}
