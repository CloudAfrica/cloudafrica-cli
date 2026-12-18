package shell

import (
	"slices"
	"testing"
)

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"/usr/local/bin/ca": "/usr/local/bin/ca",
		"/opt/my tools/ca":  "'/opt/my tools/ca'",
		"/opt/it's/ca":      `'/opt/it'\''s/ca'`,
	} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWithoutCredentials(t *testing.T) {
	got := WithoutCredentials([]string{"PATH=/bin", "CLOUDAFRICA_TOKEN=t", "cloudafrica_elevation=e"})
	if !slices.Equal(got, []string{"PATH=/bin"}) {
		t.Errorf("kept %v", got)
	}
}
