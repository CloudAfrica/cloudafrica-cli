package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"

	"github.com/CloudAfrica/cloudafrica-go"
)

// unrepeatable lists the writes a retry after a 5xx can repeat (a second
// reserved address, say), with the hint printed when a failure leaves the write
// possibly made; %[1]s is the first path parameter's given value.
var unrepeatable = map[string]string{
	"createVpcReservedIp": "The address may have been reserved anyway; check `ca vpcs reserved-ips list --vpc %[1]s` " +
		"before trying again.",
	"captureMemory": "The note may have been stored anyway; check " +
		"`ca memory-stores records list --memory-store %[1]q --mine` before trying again.",
	"importMemories": "The notes may have been imported anyway; check " +
		"`ca memory-stores records list --memory-store %[1]q` before importing again.",
	"createChannelPost": "The post may have been sent anyway, so posting it again could send it twice.",
}

// errNotRetried is a 503 to an unrepeatable write.
var errNotRetried = errors.New("HTTP 503 Service Unavailable; not retried, because a retry could repeat the write")

type singleShotKey struct{}

func singleShot(ctx context.Context) context.Context {
	return context.WithValue(ctx, singleShotKey{}, true)
}

// lostReplyError is a single-shot request that was sent and got no whole
// answer, so its write may have been made.
type lostReplyError struct{ err error }

func (e *lostReplyError) Error() string { return e.err.Error() }
func (e *lostReplyError) Unwrap() error { return e.err }

// unsureHint adds the operation's unrepeatable hint to a failure after which
// its write may have been made, and returns any other failure as it is.
func unsureHint(operationID string, err error, named ...any) error {
	var lost *lostReplyError
	var ae *cloudafrica.APIError
	switch {
	case errors.Is(err, errNotRetried):
		err = errNotRetried
	case errors.As(err, &lost), errors.As(err, &ae) && ae.Status >= http.StatusInternalServerError:
	default:
		return err
	}
	return &hintedError{err: err, hint: fmt.Sprintf(unrepeatable[operationID], named...)}
}

// unreadable is a success whose answer cannot be read: for an unrepeatable
// write, one that may have been made.
func unreadable(operationID string, err error, targets []target) error {
	if unrepeatable[operationID] == "" {
		return err
	}
	return unsureHint(operationID, &lostReplyError{err}, firstGiven(targets)...)
}

func firstGiven(targets []target) []any {
	if len(targets) == 0 {
		return nil
	}
	return []any{targets[0].given}
}

// singleShotTransport returns a 503 to a single-shot request as an error. The
// SDK retries a 503 response but returns a transport error as it is.
type singleShotTransport struct {
	base http.RoundTripper
}

func (t *singleShotTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Context().Value(singleShotKey{}) == nil {
		return t.base.RoundTrip(req)
	}
	// A refused connection or unknown host sends nothing.
	var sent atomic.Bool
	trace := &httptrace.ClientTrace{WroteHeaders: func() { sent.Store(true) }}
	once := req.Clone(httptrace.WithClientTrace(req.Context(), trace))
	// net/http resends a request that has an Idempotency-Key and GetBody when
	// its reused connection closes unanswered.
	once.GetBody = nil
	resp, err := t.base.RoundTrip(once)
	if err != nil {
		if sent.Load() {
			err = &lostReplyError{err}
		}
		return nil, err
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		resp.Body = lostReplyBody{resp.Body}
		return resp, nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	return nil, errNotRetried
}

// lostReplyBody makes a cut answer a lostReplyError.
type lostReplyBody struct{ io.ReadCloser }

func (b lostReplyBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		err = &lostReplyError{err}
	}
	return n, err
}
