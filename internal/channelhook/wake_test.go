package channelhook

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// Another hook can use up the cap while a wait is in flight, and the server will not deliver those posts to a
// wait again.
func TestAWakeSaysWhenTheCapFilledWhileItWaited(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	if _, err := update(ctx, dir, func(s *state) { s.Registered = true }); err != nil {
		t.Fatal(err)
	}
	h := &run{Runner: Runner{Getenv: os.Getenv, Now: time.Now}, dir: dir}
	h.call = func(context.Context, string, string, any) (int, []byte, error) {
		_, err := update(ctx, dir, func(s *state) { s.Delivered = lineCap })
		return 200, []byte(`{"posts":[{"id":"p1","kind":"request","author":"bo","headline":"h"}]}`), err
	}
	text, err := h.wake(ctx)
	if err != nil || !strings.Contains(text, "1 post(s) to this session are not shown") {
		t.Errorf("%q, %v", text, err)
	}
}
