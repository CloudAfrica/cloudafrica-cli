package channelhook

import (
	"strings"
	"testing"
)

func TestLineNamesTheWritersSession(t *testing.T) {
	p := Post{ID: "12345678", Kind: "message", Author: "Bo", Headline: "done", AuthorHandle: "bo~1a2b3c/app"}
	if got := line(p); !strings.Contains(got, "Bo (session:bo~1a2b3c/app) · message") {
		t.Fatal(got)
	}
	p.AuthorHandle = ""
	if got := line(p); strings.Contains(got, "session:") {
		t.Fatal(got)
	}
}
