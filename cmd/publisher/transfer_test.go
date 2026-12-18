package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/definitions"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/nointro"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/publisher"
)

type inputFixture struct {
	raw   []byte
	calls int
}

func (f *inputFixture) Acquire(_ context.Context, id string, c definitions.Catalog, stage string) (nointro.Result, error) {
	f.calls++
	if err := os.Mkdir(stage, 0700); err != nil {
		return nointro.Result{}, err
	}
	path := filepath.Join(stage, "private.input")
	if err := os.WriteFile(path, f.raw, 0600); err != nil {
		return nointro.Result{}, err
	}
	return nointro.Result{Attempt: publisher.Attempt{CatalogID: id, ExpectedName: c.ExpectedName, SourceURL: sourceURL(c), Path: &path}}, nil
}

func writeFixture(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestNoIntroTransferEndToEnd(t *testing.T) {
	const id = "no-intro/gb/standard"
	tmp := t.TempDir()
	defs := batchDefinitions(t)
	reg, err := definitions.LoadSource(defs)
	if err != nil {
		t.Fatal(err)
	}
	c := reg.Catalogs[id]
	c.Validation = definitions.Validation{MinimumGames: 1, MinimumROMs: 1}
	reg.Catalogs[id] = c
	writeFixture(t, filepath.Join(defs, "catalogs.json"), reg.Catalogs)
	state, dir, index := filepath.Join(tmp, "output"), filepath.Join(tmp, "collection"), filepath.Join(tmp, "catalog.json")
	writeFixture(t, index, collectionBase{Version: 42, Definitions: reg, Snapshot: publisher.Snapshot{Catalogs: map[string]publisher.Catalog{}}})
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(state, ".distribution-version"), 42)
	raw := []byte(fmt.Sprintf(`<datafile><header><id>%s</id><name>%s</name><version>synthetic</version><homepage>No-Intro</homepage></header><game name="Test"><rom name="a" status="nodump" /></game></datafile>`, c.ProviderSystemID, c.ExpectedName))
	adapter := &inputFixture{raw: raw}
	rd := &captureAcquirer{}
	args := []string{"--definitions", defs, "--catalog", id, "--pause-catalog", "no-intro/gbc/standard"}
	collect := append(args, "--output", dir, "--collect-no-intro", index)
	if err := runWithAdapters(collect, io.Discard, io.Discard, rd, adapter); err != nil {
		t.Fatal(err)
	}
	if adapter.calls != 1 || rd.calls != 0 {
		t.Fatal("unexpected collector routing")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "batch.json"))
	if err != nil || bytes.Contains(manifest, []byte(tmp)) || bytes.Contains(manifest, []byte("https:")) {
		t.Fatal("manifest must not include paths or URLs", err)
	}
	receive := append(args, "--output", state, "--import-no-intro", dir, "--catalog", "redump/psx/discs")
	if err := runWithAdapters(receive, io.Discard, io.Discard, rd, adapter); err != nil {
		t.Fatal(err)
	}
	s, err := publisher.LoadSnapshot(state)
	if err != nil {
		t.Fatal(err)
	}
	got := s.Catalogs[id]
	if adapter.calls != 1 || rd.calls != 1 || got.Health != "healthy" || got.Artifact.SHA256 != publisher.Hash(raw) || got.Provenance.SourceURL != sourceURL(c) || len(s.Catalogs) != 2 {
		t.Fatal("wrong input, provenance or duplicate network access", got)
	}
	if err := runWithAdapters(append(collect, "--catalog", "redump/psx/discs"), io.Discard, io.Discard, rd, adapter); err == nil || rd.calls != 1 || adapter.calls != 1 {
		t.Fatal("collection must reject Redump before I/O")
	}
}

func TestRejectUnsafeOrMismatchedBatchBeforeAnyNetwork(t *testing.T) {
	const id = "no-intro/gb/standard"
	for _, tc := range []string{"version", "selection", "digest", "wrong DAT", "file missing", "symlink", "size", "unexpected field", "unknown status", "invalid cooldown"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			writeFixture(t, filepath.Join(dir, ".distribution-version"), 42)
			b := batch{BaseVersion: 42, Entries: []entry{{ID: id, Status: "acquired", SHA256: publisher.Hash([]byte("invalid"))}}}
			file := filepath.Join(dir, "0.input")
			if tc == "symlink" {
				if err := os.Symlink("../../private", file); err != nil {
					t.Fatal(err)
				}
			} else if tc != "file missing" {
				if err := os.WriteFile(file, []byte("invalid"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			want := "does not match"
			switch tc {
			case "version":
				b.BaseVersion--
			case "selection":
				b.Entries[0].ID = "no-intro/nes/standard"
				want = "invalid acquisition entry"
			case "digest":
				b.Entries[0].SHA256 = publisher.Hash([]byte("original"))
				want = "digest mismatch"
			case "wrong DAT":
				want = "invalid No-Intro input"
			case "file missing", "symlink":
				want = "digest mismatch"
			case "size":
				if err := os.Truncate(file, publisher.MaxInput+1); err != nil {
					t.Fatal(err)
				}
				want = "digest mismatch"
			case "unknown status":
				b.Entries[0] = entry{ID: id, Status: "override"}
				want = "unknown acquisition outcome"
			case "invalid cooldown":
				x := "bad"
				b.Entries[0] = entry{ID: id, Status: "failed", RetryAt: &x}
				want = "invalid acquisition retry time"
			case "unexpected field":
				want = "noncanonical"
			}
			if tc == "unexpected field" {
				writeFixture(t, filepath.Join(dir, "batch.json"), struct {
					batch
					Path string
				}{b, "/private"})
			} else {
				writeFixture(t, filepath.Join(dir, "batch.json"), b)
			}
			rd, ni := &captureAcquirer{}, &captureNoIntro{}
			err := runWithAdapters([]string{"--definitions", "../../definitions", "--output", dir, "--import-no-intro", dir, "--catalog", "redump/psx/discs", "--catalog", id}, io.Discard, io.Discard, rd, ni)
			if err == nil || !strings.Contains(err.Error(), want) || rd.calls != 0 || ni.calls != 0 {
				t.Fatalf("invalid batch escaped preflight: %v", err)
			}
		})
	}
}

func TestBatchPreservesCooldownAndSkippedAttempts(t *testing.T) {
	reg, err := definitions.LoadSource("../../definitions")
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"no-intro/nes/standard", "no-intro/gb/standard", "no-intro/gbc/standard"}
	state, dir := t.TempDir(), filepath.Join(t.TempDir(), "batch")
	writeFixture(t, filepath.Join(state, ".distribution-version"), 7)
	retry := time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)
	skip, failed := publisher.CircuitOpen, "provider_backoff"
	previous := publisher.Snapshot{Catalogs: map[string]publisher.Catalog{ids[1]: {LastAttempt: "unchanged"}, ids[2]: {RetryAt: &retry}}}
	if err := exportBatch(dir, 7, ids, []publisher.Attempt{{CatalogID: ids[0], Failure: &failed, RetryAt: &retry}, {CatalogID: ids[1], Failure: &skip}}); err != nil {
		t.Fatal(err)
	}
	got, err := importBatch(dir, state, t.TempDir(), ids, reg, previous)
	if err != nil || len(got) != 2 || *got[0].RetryAt != retry || *got[1].Failure != skip || got[1].CatalogID != ids[1] {
		t.Fatal("failed batch did not retain outcomes", got, err)
	}
}
