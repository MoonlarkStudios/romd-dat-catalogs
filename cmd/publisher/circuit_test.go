package main

import (
	"bytes"
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/acquisition"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/definitions"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/nointro"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/publisher"
)

func failedExchange(phase, kind string) acquisition.ResponseDiagnostic {
	return acquisition.ResponseDiagnostic{Stage: "selection", Outcome: "request_failed", Transport: &acquisition.Failure{Phase: phase, Kind: kind}}
}

func TestCircuitCountsMatchingCatalogsOnly(t *testing.T) {
	requestFailed := "request_failed"
	a := publisher.Attempt{Failure: &requestFailed}
	timeout := failedExchange("connect", "timeout")
	failures := []acquisition.ResponseDiagnostic{timeout, timeout, timeout}
	first := circuit{}.observe(a, failures)
	if first.open() || !first.observe(a, failures).open() {
		t.Fatal("three retries are one catalog, two failed catalogs must open")
	}
	for _, code := range []string{"catalog_timeout", "upstream_pending", "form_changed", "provider_backoff", "incomplete_response", "invalid_document"} {
		if first.observe(publisher.Attempt{Failure: &code}, failures).observe(a, failures).open() {
			t.Fatal("non-transport failure did not reset streak", code)
		}
	}
	if first.observe(publisher.Attempt{}, nil).observe(a, failures).open() {
		t.Fatal("successful request did not reset streak")
	}
	for _, d := range [][]acquisition.ResponseDiagnostic{
		nil, {timeout, {Status: 200}, timeout}, {failedExchange("dns", "timeout"), timeout},
		{failedExchange("connect", "refused")}, {failedExchange("tls", "timeout")},
		{failedExchange("headers", "timeout")}, {failedExchange("connect", "cancelled")},
	} {
		next := first.observe(a, d)
		if next.open() || next.observe(a, failures).open() {
			t.Fatalf("inconsistent failure tripped circuit: %+v", d)
		}
	}
}

type offlineNoIntro struct{ calls int }

func (a *offlineNoIntro) Acquire(_ context.Context, id string, c definitions.Catalog, _ string) (nointro.Result, error) {
	a.calls++
	failure := "request_failed"
	r := nointro.Result{Attempt: publisher.Attempt{CatalogID: id, ExpectedName: c.ExpectedName, SourceURL: sourceURL(c), Failure: &failure}}
	for i := 1; i <= 3; i++ {
		d := failedExchange("connect", "timeout")
		d.Attempt = i
		r.Diagnostics = append(r.Diagnostics, d)
	}
	return r, nil
}

func TestProviderCircuitSkipsWithoutInventingChecksAndRecovers(t *testing.T) {
	root := filepath.Join(t.TempDir(), "state")
	args := []string{"--output", root, "--definitions", batchDefinitions(t)}
	const skipped = "no-intro/gba/standard"
	const newID = "no-intro/nes/standard"
	for _, id := range []string{"no-intro/gb/standard", "no-intro/gbc/standard", skipped} {
		args = append(args, "--catalog", id)
	}
	var out, log bytes.Buffer
	load := func() publisher.Snapshot {
		t.Helper()
		s, e := publisher.LoadSnapshot(root)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	if err := runWithAdapters(args, &out, &log, &captureAcquirer{}, &batchNoIntro{}); err != nil {
		t.Fatal(err)
	}
	before := load()
	offline, other := &offlineNoIntro{}, &captureAcquirer{}
	if err := runWithAdapters(append(args, "--catalog", newID, "--catalog", "redump/psx/discs"), &out, &log, other, offline); err != nil {
		t.Fatal(err)
	}
	after := load()
	if offline.calls != 2 || other.calls != 1 || strings.Count(log.String(), "provider_circuit_open (skipped)") != 2 || !strings.Contains(log.String(), "no-intro circuit open") {
		t.Fatal("incorrect provider routing", log.String())
	}
	if _, ok := after.Catalogs[newID]; ok {
		t.Fatal("invented first publication")
	}
	want := before.Catalogs[skipped]
	code := publisher.CircuitOpen
	want.Health, want.Error = "failed", &code
	if !reflect.DeepEqual(want, after.Catalogs[skipped]) || !reflect.DeepEqual(before.Events, after.Events) {
		t.Fatal("skipped catalog lost prior bytes, timestamps or events")
	}
	recovered := &batchNoIntro{}
	if err := runWithAdapters(args, &out, &log, &captureAcquirer{}, recovered); err != nil {
		t.Fatal(err)
	}
	current := load().Catalogs[skipped]
	if len(recovered.ids) != 3 || current.Health != "healthy" || current.Error != nil || *current.Artifact != *want.Artifact {
		t.Fatal("next invocation did not recover")
	}
}
