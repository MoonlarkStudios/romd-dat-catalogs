package distribution

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/publisher"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

func TestRenewalSkipsFreshPublicationWithoutFetchingDATs(t *testing.T) {
	f := makeFixture(t)
	f.location.Store(monitorStage(t, f, 4, f.now))
	out := filepath.Join(f.dir, "state-to-renew")
	noFetch := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("fresh directory triggered an asset request")
		return nil, nil
	})}
	plan, err := PrepareRenewal(f.root, f.server.URL+"/site", filepath.Join(f.dir, "cache"), out, "example/data", false, f.server.Client(), noFetch)
	if err != nil || plan.Renew || plan.Version != 4 || plan.NextIndexSHA256 != "" || !plan.Expires.Equal(f.now.Add(48*time.Hour)) {
		t.Fatalf("unexpected renewal: %+v %v", plan, err)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("no-op wrote publisher state", err)
	}
}

func TestRenewalChangesOnlyThePublicationVersion(t *testing.T) {
	for _, immediate := range []bool{false, true} {
		name, age := "due", 31*time.Hour
		if immediate {
			name, age = "early dispatch", time.Hour
		}
		t.Run(name, func(t *testing.T) {
			f := makeFixture(t)
			failure := "upstream_pending"
			_, err := publisher.Publish(f.state, []publisher.Attempt{{
				CatalogID: monitorCatalog, ExpectedName: monitorName,
				SourceURL: "https://example.invalid/dat", Failure: &failure,
			}}, "https://catalogs.example.invalid/", publisher.Options{Now: f.now.Add(time.Minute)})
			if err != nil {
				t.Fatal(err)
			}
			current := monitorStage(t, f, 7, f.now.Add(-age))
			f.location.Store(current)
			cache := filepath.Join(f.dir, "reader")
			before, err := f.refresh(cache)
			if err != nil {
				t.Fatal(err)
			}
			state := filepath.Join(f.dir, "renewal")
			body := read(t, "../../fixtures/example.dat")
			assets := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != "https://raw.githubusercontent.com/example/data/"+strings.Repeat("a", 40)+"/synthetic/console/standard.dat" {
					t.Fatalf("unexpected asset request: %s", req.URL)
				}
				return monitorAssetClient(body).Transport.RoundTrip(req)
			})}
			plan, err := PrepareRenewal(f.root, f.server.URL+"/site", filepath.Join(f.dir, "publisher-cache"), state, "example/data", immediate, f.server.Client(), assets)
			if err != nil || !plan.Renew || plan.Version != 7 || plan.Commit != strings.Repeat("a", 40) {
				t.Fatalf("invalid renewal plan %+v %v", plan, err)
			}
			staged := filepath.Join(f.dir, "renewed")
			_, err = StageGit(StageOptions{
				State: state, TrustDir: f.trust, Output: staged, Keys: f.online,
				Version: plan.Version + 1, Now: f.now, RetainDefinitions: true,
			}, "example/data", plan.Commit)
			if err != nil {
				t.Fatal(err)
			}
			f.location.Store(staged)
			after, err := f.refresh(cache)
			if err != nil {
				t.Fatal(err)
			}
			before.Version++
			want, err := json.Marshal(before)
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(after)
			if err != nil || !bytes.Equal(got, want) || publisher.Hash(got) != plan.NextIndexSHA256 || after.Snapshot.Catalogs[monitorCatalog].Health != "failed" {
				t.Fatal("renewal changed catalog history, availability, definitions or immutable downloads", err)
			}
			if !bytes.Equal(read(t, filepath.Join(current, "site/feed.xml")), read(t, filepath.Join(staged, "site/feed.xml"))) {
				t.Fatal("renewal changed RSS")
			}
			next, err := PrepareRenewal(f.root, f.server.URL+"/site", filepath.Join(f.dir, "publisher-cache"), state, "example/data", false, f.server.Client(), assets)
			if err != nil || next.Renew || next.Version != 8 || !next.Expires.After(plan.Expires) {
				t.Fatalf("renewal did not advance expiry or triggered a second publish: %+v %v", next, err)
			}
		})
	}
}

func TestRenewalRejectsExpiredUntrustedOrCorruptInputs(t *testing.T) {
	for _, scenario := range []string{"expired", "wrong root", "wrong repository", "bad DAT"} {
		t.Run(scenario, func(t *testing.T) {
			f := makeFixture(t)
			root, repo, age, body := f.root, "example/data", 31*time.Hour, read(t, "../../fixtures/example.dat")
			switch scenario {
			case "expired":
				age = 49 * time.Hour
			case "wrong root":
				root = makeFixture(t).root
			case "wrong repository":
				repo = "example/other"
			case "bad DAT":
				body[0] ^= 1
			}
			f.location.Store(monitorStage(t, f, 4, f.now.Add(-age)))
			out := filepath.Join(f.dir, "restore")
			_, err := PrepareRenewal(root, f.server.URL+"/site", filepath.Join(f.dir, "cache"), out, repo, true, f.server.Client(), monitorAssetClient(body))
			if err == nil || (scenario == "expired" && !errors.Is(err, &metadata.ErrExpiredMetadata{})) {
				t.Fatalf("did not reject %s correctly: %v", scenario, err)
			}
			if _, err = os.Stat(out); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("failed verification created publishable state")
			}
		})
	}
}

func TestRenewalRequiresOneImmutableCommit(t *testing.T) {
	f := makeFixture(t)
	f.location.Store(monitorStage(t, f, 1, f.now))
	idx, err := f.refresh(filepath.Join(f.dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"main", strings.Repeat("b", 40)} {
		idx.Downloads["extra"] = Asset{URL: "https://raw.githubusercontent.com/example/data/" + ref + "/another/file.dat"}
		if _, err = publishedCommit(idx, "example/data"); err == nil {
			t.Fatal("accepted unexpected reference", ref)
		}
	}
}
