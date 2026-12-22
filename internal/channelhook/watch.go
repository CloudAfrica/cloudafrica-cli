package channelhook

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Watcher hands a harness with no hooks the posts addressed to its session.
type Watcher struct {
	Call  Call
	Sleep func(context.Context, time.Duration) error
	// Check, when set, runs before each wait; its error ends the watch.
	Check func() error
	// Session is the registration: clientSession, team, ticket, repo, branch. A missing clientSession is made.
	Session map[string]any
	Refs    []string
	Out     io.Writer
	Err     io.Writer
}

// Run registers, then writes each delivered post as one JSON line until ctx ends, another watcher replaces
// this one, the API refuses the session or Check fails. It ends the session unless another watcher took it over. JSON
// keeps another agent's text inside its own field.
func (w Watcher) Run(ctx context.Context) error {
	h := &run{Runner: Runner{Sleep: w.Sleep}, call: w.Call}
	cs, _ := w.Session["clientSession"].(string)
	if cs == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		cs = hex.EncodeToString(b)
		w.Session["clientSession"] = cs
	}
	host, _ := os.Hostname()
	w.Session["host"], _, _ = strings.Cut(host, ".")
	var registered struct{ Handle string }
	if err := h.post(ctx, "/v1/channel/sessions", compact(w.Session), &registered); err != nil {
		return err
	}
	fmt.Fprintf(w.Err, "watching as %s (session %s)\n%s\n", clean(registered.Handle), cs, Rules)
	replaced := false
	defer func() {
		if replaced {
			return
		}
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if status, _, err := w.Call(end, http.MethodDelete, "/v1/channel/sessions/"+cs, nil); err != nil &&
			status != http.StatusNotFound {
			fmt.Fprintf(w.Err, "the session was not ended: %v\n", err)
		}
	}()
	if len(w.Refs) > 0 {
		// A session is on a ref after it sends the ref to the feed.
		if err := h.post(ctx, "/v1/channel/actions/feed", map[string]any{"clientSession": cs, "refs": w.Refs}, nil); err != nil {
			return err
		}
	}
	enc := json.NewEncoder(w.Out)
	enc.SetEscapeHTML(false)
	backoff := 5 * time.Second
	for ctx.Err() == nil {
		if w.Check != nil {
			if err := w.Check(); err != nil {
				return err
			}
		}
		var waited struct {
			Posts             []json.RawMessage
			Outcome           string
			RetryAfterSeconds int
		}
		callCtx, cancel := context.WithTimeout(ctx, (waitSeconds+15)*time.Second)
		err := h.post(callCtx, "/v1/channel/actions/wait",
			map[string]any{"clientSession": cs, "waitSeconds": waitSeconds}, &waited)
		cancel()
		// Set before any return, so the session stays with the watcher that took it.
		replaced = err == nil && waited.Outcome == "replaced"
		var refused *apiError
		var pause time.Duration
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.As(err, &refused) && refused.status < 500 && refused.status != http.StatusTooManyRequests:
			return err
		case err != nil:
			fmt.Fprintf(w.Err, "%v; trying again\n", err)
			pause, backoff = backoff, min(2*backoff, time.Minute)
		default:
			backoff = 5 * time.Second
			for _, p := range waited.Posts {
				if err := enc.Encode(p); err != nil {
					return err
				}
			}
			switch waited.Outcome {
			case "replaced":
				fmt.Fprintln(w.Err, "another watcher took over this session")
				return nil
			case "busy":
				pause = max(busyPause, time.Duration(waited.RetryAfterSeconds)*time.Second)
			}
		}
		if pause > 0 && w.Sleep(ctx, pause) != nil {
			return nil
		}
	}
	return nil
}
