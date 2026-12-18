package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/definitions"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/nointro"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/publisher"
)

// The collector only needs the authenticated directory produced by
// "distribution catalogs". The signer restores its own full state.
type collectionBase struct {
	Version     int64                 `json:"version"`
	Definitions *definitions.Registry `json:"definitions"`
	Snapshot    publisher.Snapshot    `json:"snapshot"`
}

func readCollectionBase(path string, registry *definitions.Registry) (collectionBase, error) {
	var base collectionBase
	b, err := os.ReadFile(path)
	if err != nil {
		return base, err
	}
	if len(b) > publisher.MaxMetadata || json.Unmarshal(b, &base) != nil || base.Version < 1 || base.Snapshot.Catalogs == nil || base.Definitions == nil {
		return base, errors.New("invalid collection directory")
	}
	return base, registry.Compatible(base.Definitions)
}

type batch struct {
	BaseVersion int64   `json:"baseVersion"`
	Entries     []entry `json:"entries"`
}

type entry struct {
	ID      string  `json:"id"`
	Status  string  `json:"status"`
	SHA256  string  `json:"sha256,omitempty"`
	RetryAt *string `json:"retryAt,omitempty"`
}

// Transfer only validated upstream inputs and bounded outcomes. No path,
// source URL, publisher state, signing material or cookie crosses jobs.
func exportBatch(dir string, version int64, active []string, attempts []publisher.Attempt) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	byID := make(map[string]publisher.Attempt)
	for _, a := range attempts {
		byID[a.CatalogID] = a
	}
	b := batch{BaseVersion: version}
	for i, id := range active {
		e := entry{ID: id}
		a, ok := byID[id]
		switch {
		case !ok:
			e.Status = "unchanged"
		case a.Path != nil:
			raw, err := os.ReadFile(*a.Path)
			if err != nil {
				return err
			}
			e.SHA256 = publisher.Hash(raw)
			e.Status = "acquired"
			if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(i)+".input"), raw, 0600); err != nil {
				return err
			}
		case a.Failure != nil && *a.Failure == publisher.CircuitOpen:
			e.Status = publisher.CircuitOpen
		default:
			e.Status = "failed"
			e.RetryAt = a.RetryAt
		}
		b.Entries = append(b.Entries, e)
	}
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "batch.json"), data, 0600)
}

func readTransferFile(root *os.Root, name string, limit int64) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("missing, unsafe or oversized acquisition file %s", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) != info.Size() {
		return nil, errors.New("incomplete acquisition file")
	}
	return b, nil
}

// Import before contacting Redump. Bind to the signer's authenticated base
// and independent selection. Revalidate each candidate and stage a private
// copy so the publisher never follows a path supplied by the collector.
func importBatch(dir, output, stage string, active []string, registry *definitions.Registry, prior publisher.Snapshot) ([]publisher.Attempt, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, err := readTransferFile(root, "batch.json", 64<<10)
	if err != nil {
		return nil, err
	}
	version, err := os.ReadFile(filepath.Join(output, ".distribution-version"))
	if err != nil {
		return nil, err
	}
	var b batch
	if json.Unmarshal(data, &b) != nil || b.BaseVersion < 1 || string(version) != strconv.FormatInt(b.BaseVersion, 10) || len(b.Entries) != len(active) {
		return nil, errors.New("acquisition batch does not match publication or selection")
	}
	canonical, err := json.Marshal(b)
	if err != nil || !bytes.Equal(canonical, data) {
		return nil, errors.New("noncanonical acquisition batch")
	}
	var attempts []publisher.Attempt
	for i, id := range active {
		e := b.Entries[i]
		c := registry.Catalogs[id]
		old, exists := prior.Catalogs[id]
		if e.ID != id || c.Provider != "no-intro" || (e.Status != "acquired" && e.SHA256 != "") || (e.Status != "failed" && e.RetryAt != nil) {
			return nil, errors.New("invalid acquisition entry")
		}
		a := publisher.Attempt{CatalogID: id, ExpectedName: c.ExpectedName, SourceURL: sourceURL(c)}
		switch e.Status {
		case "acquired":
			raw, err := readTransferFile(root, strconv.Itoa(i)+".input", publisher.MaxInput)
			if err != nil || publisher.Hash(raw) != e.SHA256 {
				return nil, fmt.Errorf("acquisition digest mismatch for %s", id)
			}
			if _, _, err := nointro.Validate(raw, c); err != nil {
				return nil, fmt.Errorf("invalid No-Intro input for %s", id)
			}
			path := filepath.Join(stage, fmt.Sprintf("received-%d.input", i))
			if err := os.WriteFile(path, raw, 0600); err != nil {
				return nil, err
			}
			a.Path = &path
		case "failed":
			if e.RetryAt != nil {
				if _, err := time.Parse(time.RFC3339Nano, *e.RetryAt); err != nil {
					return nil, errors.New("invalid acquisition retry time")
				}
				a.RetryAt = e.RetryAt
			}
			code := "acquisition_failed"
			a.Failure = &code
		case publisher.CircuitOpen:
			if !exists {
				return nil, errors.New("cannot skip an unpublished entry")
			}
			a.Failure = &e.Status
		case "unchanged":
			if exists && old.RetryAt == nil {
				return nil, errors.New("missing acquisition outcome")
			}
			continue
		default:
			return nil, errors.New("unknown acquisition outcome")
		}
		attempts = append(attempts, a)
	}
	return attempts, nil
}
