// Package acquisition provides bounded diagnostics for upstream DAT requests.
package acquisition

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"syscall"
	"time"
)

// ResponseDiagnostic is for operator logs only. Never retain error text, URLs,
// addresses, headers, form values or response text.
type ResponseDiagnostic struct {
	Attempt    int      `json:"attempt"`
	Stage      string   `json:"stage"`
	Status     int      `json:"status"`
	Bytes      int      `json:"bytes"`
	BodySHA256 string   `json:"bodySha256"`
	PageKind   string   `json:"pageKind,omitempty"`
	Outcome    string   `json:"outcome,omitempty"`
	Transport  *Failure `json:"transport,omitempty"`
}

type Failure struct {
	Phase     string `json:"phase"`
	Kind      string `json:"kind"`
	ElapsedMS int64  `json:"elapsedMs"`
}

// Trace records the last observed phase. Client timeouts can hide the
// underlying network error, and dial callbacks can outlive the request.
type Trace struct {
	start time.Time
	phase atomic.Value
}

func Track(req *http.Request) (*http.Request, *Trace) {
	t := &Trace{start: time.Now()}
	t.phase.Store("connection")
	trace := &httptrace.ClientTrace{
		DNSStart:          func(httptrace.DNSStartInfo) { t.phase.Store("dns") },
		ConnectStart:      func(_, _ string) { t.phase.Store("connect") },
		TLSHandshakeStart: func() { t.phase.Store("tls") },
		GotConn:           func(httptrace.GotConnInfo) { t.phase.Store("write") },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				t.phase.Store("headers")
			}
		},
	}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace)), t
}

func (t *Trace) Failure(err error) *Failure {
	return t.failure(t.phase.Load().(string), err)
}

func (t *Trace) BodyFailure(err error) *Failure {
	return t.failure("body", err)
}

func (t *Trace) failure(phase string, err error) *Failure {
	f := &Failure{Phase: phase, Kind: "error", ElapsedMS: time.Since(t.start).Milliseconds()}
	var netErr net.Error
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, context.Canceled):
		f.Kind = "cancelled"
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		f.Kind = "timeout"
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
		f.Kind = "not_found"
	case errors.Is(err, syscall.ECONNREFUSED):
		f.Kind = "refused"
	case errors.Is(err, syscall.ECONNRESET):
		f.Kind = "reset"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		f.Kind = "unreachable"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		f.Kind = "eof"
	}
	return f
}
