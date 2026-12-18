package main

import (
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/acquisition"
	"github.com/MoonlarkStudios/romd-dat-catalogs/internal/publisher"
)

// Count whole catalogs, not retries. The next invocation probes normally,
// subject to any provider-supplied cooldown in the restored snapshot.
const circuitThreshold = 2

type circuit struct {
	phase, kind string
	consecutive int
}

func (c circuit) open() bool { return c.consecutive >= circuitThreshold }

func (c circuit) observe(a publisher.Attempt, diagnostics []acquisition.ResponseDiagnostic) circuit {
	if a.Failure == nil || *a.Failure != "request_failed" || a.RetryAt != nil || len(diagnostics) == 0 {
		return circuit{}
	}
	// An HTTP response anywhere in the acquisition proves reachability.
	// Only uniformly failed connection setup is provider-wide evidence.
	first := diagnostics[0].Transport
	if first == nil || first.Kind == "cancelled" {
		return circuit{}
	}
	switch first.Phase {
	case "dns", "connect", "tls":
	default:
		return circuit{}
	}
	for _, d := range diagnostics {
		if d.Status != 0 || d.Transport == nil || d.Transport.Phase != first.Phase || d.Transport.Kind != first.Kind {
			return circuit{}
		}
	}
	if c.phase != first.Phase || c.kind != first.Kind {
		c = circuit{phase: first.Phase, kind: first.Kind}
	}
	c.consecutive++
	return c
}
