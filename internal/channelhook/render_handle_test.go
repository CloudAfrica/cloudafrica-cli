package channelhook

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLineNamesTheWritersSession(t *testing.T) {
	var p Post
	in := `{"id":"12345678","kind":"message","author":"Bo","headline":"done","authorHandle":"bo~1a2b3c/app"}`
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatal(err)
	}
	if got := line(p); !strings.Contains(got, "Bo (session:bo~1a2b3c/app) · message") {
		t.Fatal(got)
	}
	p.AuthorHandle = ""
	if got := line(p); strings.Contains(got, "session:") {
		t.Fatal(got)
	}
}
