package acquisition

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRequestFailurePhasesAndRedaction(t *testing.T) {
	for _, tc := range []struct {
		phase, kind string
		hook        func(*httptrace.ClientTrace)
		err         error
	}{
		{"connection", "cancelled", func(*httptrace.ClientTrace) {}, context.Canceled},
		{"dns", "not_found", func(h *httptrace.ClientTrace) { h.DNSStart(httptrace.DNSStartInfo{Host: "private-host"}) }, &net.DNSError{IsNotFound: true, Name: "private-host"}},
		{"connect", "timeout", func(h *httptrace.ClientTrace) { h.ConnectStart("tcp", "private-ip") }, context.DeadlineExceeded},
		{"connect", "refused", func(h *httptrace.ClientTrace) { h.ConnectStart("tcp", "private-ip") }, syscall.ECONNREFUSED},
		{"connect", "unreachable", func(h *httptrace.ClientTrace) { h.ConnectStart("tcp", "private-ip") }, syscall.ENETUNREACH},
		{"headers", "reset", func(h *httptrace.ClientTrace) { h.WroteRequest(httptrace.WroteRequestInfo{}) }, syscall.ECONNRESET},
		{"tls", "error", func(h *httptrace.ClientTrace) { h.TLSHandshakeStart() }, errors.New("private-certificate")},
		{"write", "eof", func(h *httptrace.ClientTrace) {
			h.GotConn(httptrace.GotConnInfo{Reused: true})
			h.WroteRequest(httptrace.WroteRequestInfo{Err: io.EOF})
		}, io.EOF},
		{"headers", "timeout", func(h *httptrace.ClientTrace) { h.WroteRequest(httptrace.WroteRequestInfo{}) }, &net.DNSError{IsTimeout: true}},
	} {
		t.Run(tc.phase, func(t *testing.T) {
			req, trace := Track(httptest.NewRequest(http.MethodGet, "https://private-host/?token=private", nil))
			tc.hook(httptrace.ContextClientTrace(req.Context()))
			f := trace.Failure(&url.Error{Op: "Get", URL: req.URL.String(), Err: tc.err})
			raw, err := json.Marshal(f)
			if err != nil || f.Phase != tc.phase || f.Kind != tc.kind || f.ElapsedMS < 0 || strings.Contains(string(raw), "private") {
				t.Fatalf("unexpected diagnostic %s, %v", raw, err)
			}
		})
	}
}

func TestHTTPTransportWaitingForHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req, trace := Track(req)
	client := server.Client()
	client.Transport.(*http.Transport).ResponseHeaderTimeout = 25 * time.Millisecond
	_, err = client.Do(req)
	f := trace.Failure(err)
	if err == nil || f.Phase != "headers" || f.Kind != "timeout" {
		t.Fatalf("unexpected response or phase: %v %+v", err, f)
	}
}
