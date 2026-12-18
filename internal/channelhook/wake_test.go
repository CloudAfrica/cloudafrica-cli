package channelhook

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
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
	mine := Account{Profile: "me", AccountID: "a1"}
	if err := (Config{Repos: map[string]Account{"*": mine}}).Save(dir); err != nil {
		t.Fatal(err)
	}
	h := &run{Runner: Runner{ConfigDir: dir, Getenv: os.Getenv, Now: time.Now}, dir: dir, acct: mine}
	h.call = func(context.Context, string, string, any) (int, []byte, error) {
		_, err := update(ctx, dir, func(s *state) { s.Delivered = lineCap })
		return 200, []byte(`{"posts":[{"id":"p1","kind":"request","author":"bo","headline":"h"}]}`), err
	}
	text, err := h.wake(ctx)
	if err != nil || !strings.Contains(text, "1 post(s) to this session are not shown") {
		t.Errorf("%q, %v", text, err)
	}
}

func TestASessionThatEndsWhileItRegistersIsDeletedAgain(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	h := &run{Runner: Runner{Getenv: os.Getenv, Now: time.Now}, dir: dir, cs: "s1"}
	var sent []string
	h.call = func(_ context.Context, method, _ string, _ any) (int, []byte, error) {
		sent = append(sent, method)
		if method == "POST" {
			if err := h.end(ctx); err != nil {
				return 0, nil, err
			}
		}
		return 200, []byte(`{"handle":"a"}`), nil
	}
	if err := h.register(ctx); !errors.Is(err, errEnded) {
		t.Errorf("register: %v", err)
	}
	s, err := update(ctx, dir, func(*state) {})
	if err != nil || !s.Ended || !slices.Equal(sent, []string{"POST", "DELETE"}) {
		t.Errorf("ended %v, sent %v, %v", s.Ended, sent, err)
	}
}

type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestAWatcherThatWasReplacedKeepsTheSessionWhenItCannotPrint(t *testing.T) {
	var sent []string
	w := Watcher{Session: map[string]any{}, Out: brokenPipe{}, Err: io.Discard,
		Call: func(_ context.Context, method, path string, _ any) (int, []byte, error) {
			sent = append(sent, method)
			if strings.HasSuffix(path, "/wait") {
				return 200, []byte(`{"posts":[{"id":"p1"}],"outcome":"replaced"}`), nil
			}
			return 200, []byte(`{"handle":"a"}`), nil
		}}
	if err := w.Run(t.Context()); !errors.Is(err, io.ErrClosedPipe) || slices.Contains(sent, "DELETE") {
		t.Errorf("%v, sent %v", err, sent)
	}
}

func TestCachedFilesOfARepoThatLeftTheAccountAreNotSent(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	mine := Account{Profile: "me", AccountID: "a1"}
	if _, err := update(ctx, dir, func(s *state) {
		s.Registered, s.Refs = true, []string{"repo:github.com/acme/app:a.go", "repo:github.com/acme/tool:b.go"}
	}); err != nil {
		t.Fatal(err)
	}
	var sent any
	h := &run{Runner: Runner{Now: time.Now}, dir: dir, acct: mine}
	h.call = func(_ context.Context, _, _ string, body any) (int, []byte, error) {
		m, _ := body.(map[string]any)
		sent = m["refs"]
		return 200, []byte(`{}`), nil
	}
	config := Config{Repos: map[string]Account{"github.com/acme/*": mine, "github.com/acme/tool": {None: true}}}
	if err := h.feed(ctx, config, &output{}); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(sent); got != "[repo:github.com/acme/app:a.go]" {
		t.Errorf("feed refs %s", got)
	}
}

func TestAWakeStopsForARepoThatNowSendsNothing(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	mine := Account{Profile: "me", AccountID: "a1"}
	save := func(a Account) {
		if err := (Config{Repos: map[string]Account{"*": a}}).Save(dir); err != nil {
			t.Fatal(err)
		}
	}
	save(mine)
	if _, err := update(ctx, dir, func(s *state) { s.Registered = true }); err != nil {
		t.Fatal(err)
	}
	h := &run{Runner: Runner{ConfigDir: dir, Getenv: os.Getenv, Now: time.Now}, dir: dir, acct: mine}
	waits := 0
	h.call = func(context.Context, string, string, any) (int, []byte, error) {
		if waits++; waits > 2 {
			return 403, nil, nil // ends a wake that did not stop by itself
		}
		save(Account{None: true})
		return 200, []byte(`{"posts":[],"outcome":"expired"}`), nil
	}
	if _, err := h.wake(ctx); err != nil || waits != 1 {
		t.Errorf("%d waits, %v", waits, err)
	}
}
