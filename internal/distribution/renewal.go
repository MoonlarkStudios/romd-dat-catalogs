package distribution

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/publisher"
)

// Check before the 12-hour monitor warning, with room for another four-hour run.
const renewalWindow = 18 * time.Hour

type Renewal struct {
	Version         int64     `json:"version"`
	Expires         time.Time `json:"expires"`
	Renew           bool      `json:"renew"`
	Commit          string    `json:"commit"`
	NextIndexSHA256 string    `json:"nextIndexSha256,omitempty"`
}

// PrepareRenewal uses the reader's current-time verification. A manual renewal
// can run early but never revives expired metadata or consults the data branch.
func PrepareRenewal(root []byte, site, cache, state, repository string, immediate bool, metadataClient, assetClient *http.Client) (Renewal, error) {
	up, err := refreshUpdater(root, site, cache, metadataClient)
	if err != nil {
		return Renewal{}, err
	}
	index, err := readIndex(up)
	if err != nil {
		return Renewal{}, err
	}
	trusted := up.GetTrustedMetadataSet()
	ts := trusted.Timestamp.Signed
	targets := trusted.Targets["targets"]
	if targets == nil || index.Version < 1 || ts.Version != index.Version || trusted.Snapshot.Signed.Version != index.Version ||
		targets.Signed.Version != index.Version {
		return Renewal{}, errors.New("renewal requires matching published metadata versions")
	}
	commit, err := publishedCommit(index, repository)
	if err != nil {
		return Renewal{}, err
	}
	plan := Renewal{Version: index.Version, Expires: ts.Expires, Commit: commit}
	if !immediate && time.Until(ts.Expires) > renewalWindow {
		return plan, nil
	}
	// Reject unsupported fields or representation changes rather than
	// silently dropping them when encoding the next version.
	current, err := json.Marshal(index)
	if err != nil {
		return Renewal{}, err
	}
	catalog := targets.Signed.Targets["catalog.json"]
	if catalog == nil || catalog.VerifyLengthHashes(current) != nil {
		return Renewal{}, errors.New("cannot preserve the exact signed index during renewal")
	}
	if err := RestorePublication(index, state, assetClient); err != nil {
		return Renewal{}, err
	}
	if !time.Now().Before(ts.Expires) {
		return Renewal{}, errors.New("timestamp expired while verifying renewal inputs")
	}

	// The staged index may advance only its publication version, including
	// when an earlier acquisition pushed DATs that Pages never published.
	index.Version++
	next, err := json.Marshal(index)
	if err != nil {
		return Renewal{}, err
	}
	plan.NextIndexSHA256 = publisher.Hash(next)
	plan.Renew = true
	return plan, nil
}

func publishedCommit(index Index, repository string) (string, error) {
	if !gitRepository.MatchString(repository) || index.Format != GitFormat || index.Definitions == nil || len(index.Downloads) == 0 {
		return "", errors.New("renewal requires a Git publication with signed definitions and downloads")
	}
	prefix := "https://raw.githubusercontent.com/" + repository + "/"
	var commit string
	for _, asset := range index.Downloads {
		path, ok := strings.CutPrefix(asset.URL, prefix)
		if !ok || !gitAssetURL.MatchString(asset.URL) {
			return "", errors.New("renewal requires immutable assets from the publishing repository")
		}
		sha, _, _ := strings.Cut(path, "/")
		if commit != "" && sha != commit {
			return "", errors.New("published DATs refer to different commits")
		}
		commit = sha
	}
	return commit, nil
}
