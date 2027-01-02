package channelhook

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A server that does not answer a rename must leave the prompt time to read the inbox.
func TestASlowRenameLeavesTimeForTheInbox(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	h := &run{Runner: Runner{Now: time.Now}, dir: t.TempDir(), cs: "cs1",
		call: func(ctx context.Context, _, _ string, _ any) (int, []byte, error) {
			<-ctx.Done()
			return 0, nil, ctx.Err()
		}}
	if _, err := update(ctx, h.dir, func(s *state) { s.Registered, s.TitleWanted = true, "mg-k8s" }); err != nil {
		t.Fatal(err)
	}
	h.rename(ctx)
	if ctx.Err() != nil {
		t.Error("the rename used up the prompt's time")
	}
	if h.log == nil {
		t.Error("the failed rename was not logged")
	}
}

func TestRegistrationsOfOneSessionDoNotOverlap(t *testing.T) {
	var open, most atomic.Int32
	h := &run{Runner: Runner{Now: time.Now}, dir: t.TempDir(), cs: "cs1",
		call: func(context.Context, string, string, any) (int, []byte, error) {
			if n := open.Add(1); n > most.Load() {
				most.Store(n)
			}
			time.Sleep(50 * time.Millisecond)
			open.Add(-1)
			return http.StatusOK, []byte(`{"handle":"ann/app"}`), nil
		}}
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if err := h.registerIn(t.Context(), ""); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if most.Load() != 1 {
		t.Errorf("%d registrations ran at once", most.Load())
	}
}
