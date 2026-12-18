package distribution

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/definitions"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/publisher"
)

func TestFreshnessTracksActivePublishedCatalogsByProvider(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	last := now.Add(-19 * time.Hour).Format(time.RFC3339Nano)
	old := now.Add(-30 * 24 * time.Hour).Format(time.RFC3339Nano)
	paused := "publication_paused"
	registry, err := definitions.LoadSource("../../definitions")
	if err != nil {
		t.Fatal(err)
	}
	catalogs := map[string]publisher.Catalog{
		monitorCatalog:              {Health: "failed"},
		"no-intro/gb/standard":      {Health: "failed", Error: &paused, LastSuccessfulCheck: &old},
		"no-intro/nes/standard":     {Health: "failed", LastSuccessfulCheck: &last},
		"no-intro/genesis/standard": {Health: "failed", LastSuccessfulCheck: &last},
		"redump/psx/discs":          {Health: "healthy", LastSuccessfulCheck: &last, LastChanged: &old},
	}
	index := Index{Definitions: registry, Snapshot: publisher.Snapshot{Catalogs: catalogs}}
	providers := providerFreshness(index, now)
	n, r := providers["no-intro"], providers["redump"]
	if len(providers) != 2 || n == nil || r == nil || n.Active != 2 || n.Paused != 1 || n.Alert != "provider_refresh_failed" ||
		!slices.Equal(n.Failed, []string{"no-intro/genesis/standard", "no-intro/nes/standard"}) || len(n.Stale) != 0 ||
		r.Active != 1 || r.Alert != "" || r.OldestSuccess == nil || !r.OldestSuccess.Equal(now.Add(-19*time.Hour)) {
		t.Fatalf("provider isolation lost: %+v %+v", n, r)
	}
	catalogs["no-intro/genesis/standard"] = publisher.Catalog{Health: "healthy", LastSuccessfulCheck: &last}
	n = providerFreshness(index, now)["no-intro"]
	if n.Alert != "" || !slices.Equal(n.Failed, []string{"no-intro/nes/standard"}) {
		t.Fatalf("a recent isolated failure must remain visible without paging: %+v", n)
	}
	delete(catalogs, "no-intro/genesis/standard")
	delete(catalogs, "no-intro/nes/standard")
	n = providerFreshness(index, now)["no-intro"]
	if n.Alert != "" || n.Active != 0 || n.Paused != 1 || len(n.Stale) != 0 {
		t.Fatalf("paused provider must stay quiet: %+v", n)
	}
}

func TestFreshnessSurvivesRenewalAndRejectsMissingOrInvalidChecks(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	boundary := now.Add(-36 * time.Hour)
	justFresh := boundary.Add(time.Nanosecond).Format(time.RFC3339Nano)
	atLimit := boundary.Format(time.RFC3339Nano)
	future := now.Add(time.Minute).Format(time.RFC3339Nano)
	bad := "invalid"
	const id = "redump/psx/discs"
	for _, tc := range []struct {
		name  string
		last  *string
		alert bool
	}{
		{"inside grace", &justFresh, false},
		{"36 hours", &atLimit, true},
		{"missing", nil, true},
		{"invalid", &bad, true},
		{"future", &future, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			index := Index{
				Definitions: &definitions.Registry{Catalogs: map[string]definitions.Catalog{id: {Provider: "redump"}}},
				Snapshot: publisher.Snapshot{PublishedAt: now.Format(time.RFC3339Nano), Catalogs: map[string]publisher.Catalog{
					id: {Health: "healthy", LastAttempt: now.Format(time.RFC3339Nano), LastSuccessfulCheck: tc.last},
				}},
			}
			p := providerFreshness(index, now)["redump"]
			if (p.Alert == "stale_catalogs") != tc.alert || (tc.alert && !slices.Equal(p.Stale, []string{id})) || (!tc.alert && p.Alert != "") {
				t.Fatalf("unexpected freshness: %+v", p)
			}
		})
	}
}

func TestSignedProviderAlertIndependentOfMirrorAndClearedByRecovery(t *testing.T) {
	f := makeFixture(t)
	const id = "redump/psx/discs"
	registry, err := definitions.LoadSource("../../definitions")
	if err != nil {
		t.Fatal(err)
	}
	name := registry.Catalogs[id].ExpectedName
	raw := read(t, "../../fixtures/example.dat")
	path := filepath.Join(f.dir, "fixture.dat")
	if err := os.WriteFile(path, bytes.Replace(raw, []byte(monitorName), []byte(name), 1), 0600); err != nil {
		t.Fatal(err)
	}
	publish := func(version int64, success bool) {
		t.Helper()
		a := publisher.Attempt{CatalogID: id, ExpectedName: name, SourceURL: "https://example.invalid/dat"}
		if success {
			a.Path = &path
		} else {
			failure := "request_failed"
			a.Failure = &failure
		}
		if _, err := publisher.Publish(f.state, []publisher.Attempt{a}, "https://catalogs.example.invalid/", publisher.Options{Now: f.now}); err != nil {
			t.Fatal(err)
		}
		f.location.Store(monitorStage(t, f, version, f.now))
	}
	publish(1, true)
	publish(2, false)
	assets := monitorAssetClient(raw)
	r := monitorCheck(t, f, f.server.Client(), assets)
	if !r.Verified || r.Alert != "" || r.ConsecutiveFailures != 0 || r.UpstreamHealth != "healthy" || !r.HasProviderAlert() ||
		r.Providers["redump"].Alert != "provider_refresh_failed" || r.Providers["redump"].OldestSuccess == nil {
		t.Fatalf("a failed provider outside the probe must alert independently: %+v", r)
	}
	r = monitorCheck(t, f, f.server.Client(), monitorAssetClient([]byte("corrupt")))
	if r.Verified || !r.HasProviderAlert() || r.Failure != "candidate_verification_failed" {
		t.Fatalf("signed provider status lost when the DAT failed: %+v", r)
	}
	publish(3, true)
	r = monitorCheck(t, f, f.server.Client(), assets)
	if !r.Verified || r.HasProviderAlert() || r.ConsecutiveFailures != 0 || len(r.Providers["redump"].Failed) != 0 {
		t.Fatalf("a successful unchanged check must clear the alert: %+v", r)
	}
	f.location.Store(monitorStage(t, f, 1, f.now.Add(-time.Minute)))
	r = monitorCheck(t, f, f.server.Client(), assets)
	if r.Verified || r.Providers != nil || r.LastVerified.Version != 3 {
		t.Fatalf("never infer current upstream health after rollback: %+v", r)
	}
}

func TestProviderCoverageRequiresVerifiedDirectory(t *testing.T) {
	if (MirrorReport{}).HasProviderAlert() || !(MirrorReport{Verified: true}).HasProviderAlert() {
		t.Fatal("only a verified empty directory should trigger a coverage alert")
	}
}
