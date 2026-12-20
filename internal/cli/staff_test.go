package cli

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// staff is a harness for the staff edition, recording what `update` was handed.
func staff(t *testing.T, code int) (*harness, *[]string) {
	t.Helper()
	h := newHarness(t)
	var got []string
	h.staffUpdate = func(_ context.Context, args []string) int {
		got = append([]string{"called"}, args...)
		return code
	}
	return h, &got
}

func TestStaffUpdateReplacesTheReleaseUpdate(t *testing.T) {
	n := releases(t, http.StatusOK, "v9.0.0")
	h, got := staff(t, 0)
	h.mustRun("update", "--env", "prod")
	if want := []string{"called", "--env", "prod"}; !slices.Equal(*got, want) {
		t.Errorf("hook got %q, want %q", *got, want)
	}
	if n.Load() != 0 {
		t.Errorf("asked GitHub %d times", n.Load())
	}
}

func TestStaffUpdateIsHandedTheFlagsWrittenBeforeIt(t *testing.T) {
	h, got := staff(t, 0)
	h.mustRun("-q", "update", "--env", "prod")
	if want := []string{"called", "-q", "--env", "prod"}; !slices.Equal(*got, want) {
		t.Errorf("hook got %q, want %q", *got, want)
	}
}

func TestStaffUpdatePassesTheExitCodeThrough(t *testing.T) {
	h, _ := staff(t, 3)
	if code := h.run("update"); code != 3 {
		t.Errorf("exit %d, want 3", code)
	}
	if h.stderr.Len() != 0 {
		t.Errorf("stderr: %s", h.stderr)
	}
}

func TestStaffVersionPrintsNoNewerReleaseNotice(t *testing.T) {
	n := releases(t, http.StatusOK, "v9.0.0")
	h, _ := staff(t, 0)
	h.cacheDir = t.TempDir()
	h.tty = true
	h.mustRun("version")
	if n.Load() != 0 || h.stderr.Len() != 0 {
		t.Errorf("%d requests, stderr: %s", n.Load(), h.stderr)
	}
}

func TestOpsIsListedInTheStaffEditionOnly(t *testing.T) {
	h, _ := staff(t, 0)
	h.mustRun("--help")
	if !strings.Contains(h.stdout.String(), "  ops ") {
		t.Errorf("ops not listed:\n%s", h.stdout)
	}
	public := newHarness(t)
	public.mustRun("--help")
	if strings.Contains(public.stdout.String(), "  ops ") {
		t.Errorf("public ca lists ops:\n%s", public.stdout)
	}
}

func TestOpsThroughARootFlagIsAUsageError(t *testing.T) {
	for _, args := range [][]string{
		{"-o", "json", "ops", "cp", "/api/x", "-X", "POST"},
		{"--profile", "x", "ops", "whoami"},
		{"-q", "ops"},
	} {
		h, _ := staff(t, 0)
		h.exe = "cloudafrica"
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("ca %v: exit %d, want %d; stdout: %s", args, code, ExitUsage, h.stdout)
		}
		if !strings.Contains(h.stderr.String(), "must be the first argument: cloudafrica ops <command>") {
			t.Errorf("ca %v: stderr: %s", args, h.stderr)
		}
	}
}
