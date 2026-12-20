package staffkit

import (
	"context"
	"slices"
	"testing"
)

func options() Options {
	return Options{
		Version:     "1.2.3",
		OpenBrowser: func(string) error { return nil },
		Update:      func(context.Context, []string) int { return 0 },
		Executable:  func() (string, error) { return "/opt/bin/ca", nil },
	}
}

func TestNewAppMakesTheStaffEdition(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, err := newApp(options())
	if err != nil {
		t.Fatal(err)
	}
	if app.StaffUpdate == nil {
		t.Error("update is the public one")
	}
	if got, _ := app.Executable(); got != "/opt/bin/ca" {
		t.Errorf("executable = %q", got)
	}
}

func TestRunExecutesArgs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	o := options()
	var got []string
	o.Args = []string{"update", "x"}
	o.Update = func(_ context.Context, args []string) int { got = args; return 3 }
	if code := Run(context.Background(), o); code != 3 || !slices.Equal(got, []string{"x"}) {
		t.Errorf("exit %d, update got %q", code, got)
	}
}

func TestRunReadsNilArgsAsAnEmptyCommandLine(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	// This test binary's own os.Args[1:] are -test flags, which ca refuses.
	if code := Run(context.Background(), options()); code != 0 {
		t.Errorf("exit %d", code)
	}
}

func TestNewAppDropsTheLeadingV(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	o := options()
	o.Version = "v1.2.3"
	app, err := newApp(o)
	if err != nil {
		t.Fatal(err)
	}
	if app.Version != "1.2.3" {
		t.Errorf("version = %q", app.Version)
	}
}

func TestNewAppRefusesAMissingOption(t *testing.T) {
	for name, unset := range map[string]func(*Options){
		"Version":     func(o *Options) { o.Version = "" },
		"OpenBrowser": func(o *Options) { o.OpenBrowser = nil },
		"Update":      func(o *Options) { o.Update = nil },
		"Executable":  func(o *Options) { o.Executable = nil },
	} {
		o := options()
		unset(&o)
		if _, err := newApp(o); err == nil {
			t.Errorf("no %s: accepted", name)
		}
	}
}
