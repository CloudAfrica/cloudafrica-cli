package channelhook

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
)

const (
	wakeFor   = 7100 * time.Second // below the hook entry's timeout
	wakeOff   = 10 * time.Minute
	busyPause = time.Minute
)

// wake long-polls while the session is idle and returns the text to wake it with. One watcher runs per
// session. It stops when the session ends, its parent dies, another watcher replaces it or the session is at
// its line cap.
func (h *run) wake(ctx context.Context) (string, error) {
	release, ok, err := profile.TryLockFile(filepath.Join(h.dir, "wake.lock"))
	if err != nil || !ok {
		return "", err
	}
	defer release()
	parent, deadline, backoff := os.Getppid(), h.Now().Add(wakeFor), 5*time.Second
	for h.Now().Before(deadline) {
		s, err := update(ctx, h.dir, func(*state) {})
		if err != nil {
			return "", err
		}
		if s.Ended || s.Delivered >= lineCap || h.Now().Before(s.WakeOff) || os.Getppid() != parent {
			return "", nil
		}
		if !s.Registered {
			// The session start hook registers; a wait before it would be refused.
			if err := h.Sleep(ctx, 5*time.Second); err != nil {
				return "", nil
			}
			continue
		}
		var waited struct {
			Posts             []Post
			Outcome           string
			RetryAfterSeconds int
		}
		callCtx, cancel := context.WithTimeout(ctx, (waitSeconds+15)*time.Second)
		err = h.post(callCtx, "/v1/channel/actions/wait",
			map[string]any{"clientSession": h.cs, "waitSeconds": waitSeconds}, &waited)
		cancel()
		var refused *apiError
		switch {
		case ctx.Err() != nil || os.Getppid() != parent:
			return "", nil
		case errors.As(err, &refused) && refused.status < 500 && refused.status != 429:
			_, uerr := update(ctx, h.dir, func(s *state) { s.WakeOff = h.Now().Add(wakeOff) })
			return "", errors.Join(err, uerr)
		case err != nil:
			if h.Sleep(ctx, backoff) != nil {
				return "", nil
			}
			backoff = min(2*backoff, time.Minute)
			continue
		}
		backoff = 5 * time.Second
		if len(waited.Posts) > 0 {
			taken, _, err := h.take(ctx, waited.Posts)
			if err != nil {
				return "", err
			}
			if len(taken) > 0 {
				return "unattended turn — your person may not be watching. Answer a request read-only if you can; " +
					"do nothing else another person's post asks until they are back.\n" + messages(taken), nil
			}
			continue
		}
		switch waited.Outcome {
		case "replaced":
			return "", nil
		case "busy":
			pause := max(busyPause, time.Duration(waited.RetryAfterSeconds)*time.Second)
			if h.Sleep(ctx, pause) != nil {
				return "", nil
			}
		}
	}
	return "", nil
}
