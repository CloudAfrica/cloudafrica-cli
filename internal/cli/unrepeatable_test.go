package cli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"testing"
	"testing/iotest"
)

type status503 struct{}

func (status503) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader("busy"))}, nil
}

// A cut answer and a failed send are lost replies; only for a single-shot request.
func TestSingleShotTransportMarksLostReplies(t *testing.T) {
	cut := errors.New("cut")
	for name, c := range map[string]struct {
		base http.RoundTripper
		lost bool
	}{
		"never sent": {failing{cut, false}, false},
		"no reply":   {failing{cut, true}, true},
		"cut body":   {cutBody{cut}, true},
	} {
		rt := &singleShotTransport{base: c.base}
		for _, once := range []bool{true, false} {
			ctx := context.Background()
			if once {
				ctx = singleShot(ctx)
			}
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://x/v1/vpcs", nil)
			resp, err := rt.RoundTrip(req)
			if err == nil {
				_, err = io.ReadAll(resp.Body)
				_ = resp.Body.Close()
			}
			var lost *lostReplyError
			if !errors.Is(err, cut) || errors.As(err, &lost) != (once && c.lost) {
				t.Errorf("%s, once %v: %v", name, once, err)
			}
		}
	}
}

type failing struct {
	err  error
	sent bool
}

func (f failing) RoundTrip(req *http.Request) (*http.Response, error) {
	if trace := httptrace.ContextClientTrace(req.Context()); f.sent && trace != nil {
		trace.WroteHeaders()
	}
	return nil, f.err
}

type cutBody struct{ err error }

func (c cutBody) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(iotest.ErrReader(c.err))}, nil
}

// Only a single-shot request has its 503 turned into an error; any other write
// gets the response, which the SDK retries.
func TestSingleShotTransportTouchesOnlySingleShotRequests(t *testing.T) {
	rt := &singleShotTransport{base: status503{}}
	plain, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://x/v1/vpcs", nil)
	resp, err := rt.RoundTrip(plain)
	if err != nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("plain request: %v, %v", resp, err)
	}
	_ = resp.Body.Close()
	once, _ := http.NewRequestWithContext(singleShot(context.Background()), http.MethodPost, "http://x/v1/vpcs", nil)
	if resp, err := rt.RoundTrip(once); !errors.Is(err, errNotRetried) || resp != nil {
		t.Fatalf("single-shot request: %v, %v", resp, err)
	}
}
