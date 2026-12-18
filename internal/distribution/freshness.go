package distribution

import (
	"slices"
	"time"
)

// Daily acquisition has twelve hours of scheduling slack. A renewal only
// advances TUF metadata and must never restart this clock.
const staleAfter = 36 * time.Hour

type ProviderFreshness struct {
	Active        int        `json:"active"`
	Paused        int        `json:"paused"`
	Failed        []string   `json:"failed,omitempty"`
	Stale         []string   `json:"stale,omitempty"`
	OldestSuccess *time.Time `json:"oldestSuccess,omitempty"`
	Alert         string     `json:"alert,omitempty"`
}

// Use the provider binding from the authenticated registry. Definitions alone
// do not enable a catalog, and the synthetic fixture has no provider binding.
func providerFreshness(index Index, now time.Time) map[string]*ProviderFreshness {
	providers := make(map[string]*ProviderFreshness)
	for id, def := range index.Definitions.Catalogs {
		catalog, published := index.Snapshot.Catalogs[id]
		if !published {
			continue
		}
		p := providers[def.Provider]
		if p == nil {
			p = &ProviderFreshness{}
			providers[def.Provider] = p
		}
		if catalog.Health == "failed" && catalog.Error != nil && *catalog.Error == "publication_paused" {
			p.Paused++
			continue
		}
		p.Active++
		if catalog.Health != "healthy" {
			p.Failed = append(p.Failed, id)
		}
		var stamp string
		if catalog.LastSuccessfulCheck != nil {
			stamp = *catalog.LastSuccessfulCheck
		}
		last, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil || last.IsZero() || last.After(now) {
			p.Stale = append(p.Stale, id)
			continue
		}
		if p.OldestSuccess == nil || last.Before(*p.OldestSuccess) {
			p.OldestSuccess = &last
		}
		if now.Sub(last) >= staleAfter {
			p.Stale = append(p.Stale, id)
		}
	}
	for _, p := range providers {
		slices.Sort(p.Failed)
		slices.Sort(p.Stale)
		switch {
		case p.Active > 0 && len(p.Failed) == p.Active:
			p.Alert = "provider_refresh_failed"
		case len(p.Stale) > 0:
			p.Alert = "stale_catalogs"
		}
	}
	return providers
}

// HasProviderAlert requires provider coverage only after successful
// verification. A directory outage follows the existing mirror retry policy.
func (r MirrorReport) HasProviderAlert() bool {
	if r.Verified && len(r.Providers) == 0 {
		return true
	}
	for _, p := range r.Providers {
		if p.Alert != "" {
			return true
		}
	}
	return false
}
