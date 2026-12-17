// Package nointro acquires one reviewed public Standard DAT through Datomatic's
// anonymous form. It does not discover platforms, log in, or execute JavaScript.
package nointro

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/definitions"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/publisher"
)

const formLimit = 1 << 20
const requestGap = 5 * time.Second

// Datomatic serves this notice while an official export is being generated.
// It is an upstream availability failure, not evidence of a changed form.
func exportPending(raw []byte) bool {
	for _, f := range forms.FindAllStringSubmatch(string(raw), -1) {
		a, err := attrs(f[1])
		if err != nil || a["name"] != "main_form" {
			continue
		}
		notice := strings.Join(strings.Fields(html.UnescapeString(f[2])), " ")
		if strings.Contains(notice, "The requested file is temporarily not available.") &&
			strings.Contains(notice, "it's added to the queue.") {
			return true
		}
		if strings.Contains(notice, "The file has already been added to the queue and is temporarily not available.") &&
			strings.Contains(notice, "Position in the queue:") {
			return true
		}
	}
	return false
}

var number = regexp.MustCompile(`^[1-9][0-9]{0,5}$`)

// ResponseDiagnostic contains only bounded structural metadata, never cookies, URLs or response text.
type ResponseDiagnostic struct {
	Attempt    int    `json:"attempt"`
	Stage      string `json:"stage"`
	Status     int    `json:"status"`
	Bytes      int    `json:"bytes"`
	BodySHA256 string `json:"bodySha256"`
	PageKind   string `json:"pageKind,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
}

type Result struct {
	Diagnostics []ResponseDiagnostic
	Attempt     publisher.Attempt
	SHA256      string
	Counts      publisher.Counts
	Code        string
}

type Adapter struct {
	origin              string
	client              *http.Client
	approvedTermsSHA256 string
	termsBlock          string
	gate                chan struct{}
	next                time.Time
	gap                 time.Duration
}

func SourceURL(system string) string {
	return "https://datomatic.no-intro.org/index.php?page=download&op=dat&s=" + system
}
func New() *Adapter {
	return newAdapter("https://datomatic.no-intro.org", http.DefaultTransport, requestGap)
}
func NewWithTermsApproval(sha256 string) (*Adapter, error) {
	a := New()
	if err := a.setTermsApproval(sha256); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *Adapter) setTermsApproval(sha256 string) error {
	if sha256 == "" {
		return nil
	}
	if !lowercaseHex64.MatchString(sha256) {
		return errors.New("No-Intro terms approval must be a lowercase SHA-256 digest")
	}
	a.approvedTermsSHA256 = sha256
	// The upstream records consent in the anonymous session. Keep it only for
	// this serialized publisher run and never export the cookies.
	a.client.Jar, _ = cookiejar.New(nil)
	return nil
}

func newAdapter(origin string, transport http.RoundTripper, gap time.Duration) *Adapter {
	return &Adapter{origin: origin, gap: gap, gate: make(chan struct{}, 1), client: &http.Client{Transport: transport, Timeout: 30 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Acquire makes at most three attempts within one two-minute deadline. Only
// transport failures and unexpected preparation responses are retried. Queued
// exports, provider cooldowns, form drift and invalid documents fail immediately.
func (a *Adapter) Acquire(parent context.Context, id string, c definitions.Catalog, stage string) (Result, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	if err := os.Mkdir(stage, 0700); err != nil {
		return Result{}, err
	}
	var diagnostics []ResponseDiagnostic
	for attempt := 1; ; attempt++ {
		result, err := a.acquire(ctx, id, c, stage)
		for i := range result.Diagnostics {
			result.Diagnostics[i].Attempt = attempt
		}
		diagnostics = append(diagnostics, result.Diagnostics...)
		result.Diagnostics = diagnostics
		if err != nil && err != ctx.Err() {
			return result, err
		}
		if ctx.Err() != nil {
			return result.interrupted(parent)
		}
		if attempt == 3 ||
			(result.Code != "prepare_failed" && result.Code != "request_failed" && result.Code != "incomplete_response") {
			return result, err
		}
		// Backoff supplements the shared provider admission gap; cancellation stops it.
		timer := time.NewTimer(a.gap * time.Duration(1<<(attempt-1)))
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return result.interrupted(parent)
		}
	}
}

// Only exhaustion of this catalog's budget is recoverable. A cancelled
// publisher must stop, even if it was waiting for admission or a retry.
func (r Result) interrupted(parent context.Context) (Result, error) {
	if err := parent.Err(); err != nil {
		return r, err
	}
	r.Code = "catalog_timeout"
	r.SHA256, r.Counts = "", publisher.Counts{}
	r.Attempt.Path = nil
	r.Attempt.Failure = &r.Code
	return r, nil
}

func (a *Adapter) acquire(ctx context.Context, id string, c definitions.Catalog, stage string) (Result, error) {
	r := Result{Attempt: publisher.Attempt{CatalogID: id, ExpectedName: c.ExpectedName, SourceURL: SourceURL(c.ProviderSystemID)}}
	if a.client == nil || a.gate == nil || c.Provider != "no-intro" || c.Representation != "standard" || !number.MatchString(c.ProviderSystemID) || id != "no-intro/"+c.SystemID+"/standard" || c.ExpectedName == "" || c.Validation.MinimumGames < 1 || c.Validation.MinimumROMs < 1 {
		return r, errors.New("invalid No-Intro adapter or reviewed catalog")
	}
	select {
	case a.gate <- struct{}{}:
		defer func() { <-a.gate }()
	case <-ctx.Done():
		return r, ctx.Err()
	}
	client := *a.client
	if client.Jar == nil {
		client.Jar, _ = cookiejar.New(nil)
	}
	fail := func(code string) (Result, error) {
		r.Code = code
		r.Attempt.Failure = &r.Code
		if len(r.Diagnostics) > 0 {
			r.Diagnostics[len(r.Diagnostics)-1].Outcome = code
		}
		return r, nil
	}
	if a.termsBlock != "" {
		return fail(a.termsBlock)
	}
	if time.Until(a.next) > a.gap {
		stamp := a.next.UTC().Format(time.RFC3339Nano)
		r.Attempt.RetryAt = &stamp
		return fail("provider_backoff")
	}
	source := a.origin + "/index.php?page=download&op=dat&s=" + c.ProviderSystemID
	request := func(step, target string, values url.Values, limit int) ([]byte, *http.Response, string) {
		if delay := time.Until(a.next); delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-ctx.Done():
				return nil, nil, "cancelled"
			}
		}
		method := http.MethodGet
		var body io.Reader
		if values != nil {
			method = http.MethodPost
			body = strings.NewReader(values.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, target, body)
		if err != nil {
			return nil, nil, "request_failed"
		}
		req.Header.Set("User-Agent", "ROMD-DAT-Catalogs/experimental (+https://github.com/MoonlarkStudios/romd-dat-catalogs)")
		req.Header.Set("Accept-Encoding", "identity")
		if values != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		a.next = time.Now().Add(a.gap)
		diagnostic := ResponseDiagnostic{Stage: step}
		defer func() { r.Diagnostics = append(r.Diagnostics, diagnostic) }()
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, "request_failed"
		}
		defer resp.Body.Close()
		diagnostic.Status = resp.StatusCode
		if resp.StatusCode == 429 || resp.StatusCode == 503 {
			a.next = retryAt(resp.Header.Get("Retry-After"), time.Now())
			if a.next.Before(time.Now().Add(a.gap)) {
				a.next = time.Now().Add(a.gap)
			}
			stamp := a.next.UTC().Format(time.RFC3339Nano)
			r.Attempt.RetryAt = &stamp
			return nil, resp, "provider_backoff"
		}
		if resp.StatusCode != 200 && resp.StatusCode != 302 {
			return nil, resp, "http_status"
		}
		if encoding := resp.Header.Get("Content-Encoding"); encoding != "" && encoding != "identity" {
			return nil, resp, "unexpected_encoding"
		}
		if resp.ContentLength > int64(limit) {
			return nil, resp, "size_limit"
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
		diagnostic.Bytes = len(b)
		diagnostic.BodySHA256 = fmt.Sprintf("%x", sha256.Sum256(b))
		if step != "download" && step != "terms_document" {
			diagnostic.PageKind = "unrecognized"
			if termsForm(b) != nil {
				diagnostic.PageKind = "terms_prompt"
			} else if exportPending(b) {
				diagnostic.PageKind = "queued_export"
			} else if _, e := prepareForm(b, c); e == nil {
				diagnostic.PageKind = "selection_form"
			} else if _, e := downloadForm(b); e == nil {
				diagnostic.PageKind = "download_form"
			}
		}
		if err != nil {
			return nil, resp, "incomplete_response"
		}
		if len(b) > limit {
			return nil, resp, "size_limit"
		}
		return b, resp, ""
	}
	form, resp, code := request("selection", source, nil, formLimit)
	if code != "" {
		return fail(code)
	}
	if resp.StatusCode != 200 {
		return fail("unexpected_redirect")
	}
	if consent := termsForm(form); consent != nil {
		if a.approvedTermsSHA256 == "" {
			a.termsBlock = "terms_acceptance_required"
			return fail(a.termsBlock)
		}
		terms, response, code := request("terms_document", a.origin+"/terms.html", nil, formLimit)
		if code != "" {
			return fail(code)
		}
		if response.StatusCode != http.StatusOK || publisher.Hash(terms) != a.approvedTermsSHA256 {
			a.termsBlock = "terms_changed"
			return fail(a.termsBlock)
		}
		accepted, response, code := request("terms_accept", source, consent, formLimit)
		if code != "" {
			return fail(code)
		}
		if response.StatusCode == http.StatusFound {
			redirect, err := response.Location()
			if err != nil || redirect.Scheme+"://"+redirect.Host != a.origin || redirect.Path != "/index.php" {
				return fail("unexpected_redirect")
			}
		} else if termsForm(accepted) != nil {
			return fail("terms_acceptance_rejected")
		}
		// Fetch the original system URL using the same anonymous session.
		form, resp, code = request("selection", source, nil, formLimit)
		if code != "" {
			return fail(code)
		}
		if resp.StatusCode != http.StatusOK {
			return fail("unexpected_redirect")
		}
		if termsForm(form) != nil {
			return fail("terms_acceptance_rejected")
		}
	}
	if exportPending(form) {
		return fail("upstream_pending")
	}
	values, err := prepareForm(form, c)
	if err != nil {
		return fail("form_changed")
	}
	form, resp, code = request("prepare", source, values, formLimit)
	if code != "" {
		return fail(code)
	}
	if resp.StatusCode == 200 && exportPending(form) {
		return fail("upstream_pending")
	}
	if resp.StatusCode != 302 {
		return fail("prepare_failed")
	}
	manager, err := managerURL(a.origin, resp.Header.Get("Location"), c.ProviderSystemID)
	if err != nil {
		return fail("unexpected_redirect")
	}
	form, resp, code = request("manager", manager, nil, formLimit)
	if code != "" {
		return fail(code)
	}
	if resp.StatusCode != 200 {
		return fail("unexpected_redirect")
	}
	if exportPending(form) {
		return fail("upstream_pending")
	}
	values, err = downloadForm(form)
	if err != nil {
		return fail("form_changed")
	}
	raw, resp, code := request("download", manager, values, publisher.MaxInput)
	if code != "" {
		return fail(code)
	}
	if resp.StatusCode != 200 {
		return fail("unexpected_redirect")
	}
	document, counts, err := Validate(raw, c)
	if err != nil {
		return fail("invalid_document")
	}
	r.Counts = counts
	r.SHA256 = publisher.Hash(document)
	path, err := filepath.Abs(filepath.Join(stage, "catalog.input"))
	if err != nil {
		return r, err
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		return r, err
	}
	r.Attempt.Path = &path
	return r, nil
}

func managerURL(origin, location, system string) (string, error) {
	base, err := url.Parse(origin)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(location)
	if err != nil {
		return "", err
	}
	u = base.ResolveReference(u)
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil || u.Fragment != "" || u.Path != "/index.php" || len(q) != 3 || len(q["page"]) != 1 || q.Get("page") != "manager" || len(q["s"]) != 1 || q.Get("s") != system || len(q["download"]) != 1 || !number.MatchString(q.Get("download")) {
		return "", errors.New("unexpected manager URL")
	}
	return u.String(), nil
}
func retryAt(value string, now time.Time) time.Time {
	if value != "" && strings.Trim(value, "0123456789") == "" {
		seconds, err := strconv.ParseUint(value, 10, 64)
		ceiling := time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
		if err != nil || seconds > uint64(ceiling.Unix()-now.Unix()) {
			return ceiling
		}
		return time.Unix(now.Unix()+int64(seconds), int64(now.Nanosecond()))
	}
	if date, err := http.ParseTime(value); err == nil && date.After(now) {
		return date
	}
	return now.Add(time.Minute)
}
