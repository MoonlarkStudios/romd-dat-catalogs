#!/usr/bin/env bash
set -euo pipefail
jq -Rn -r '
  [inputs | capture("^catalog (?<provider>[^/ ]+)/[^ ]+ response: (?<response>.+)$")
   | .provider as $p | .response | fromjson | select(.transport)
   | {provider: $p, stage, phase: .transport.phase, kind: .transport.kind, ms: .transport.elapsedMs}]
  | group_by(.provider, .stage, .phase, .kind)[]
  | "- \(.[0].provider) \(.[0].stage) / \(.[0].phase) / \(.[0].kind) — \(length) failed, max \(map(.ms) | max) ms"
' publication-diagnostics.log >> "$GITHUB_STEP_SUMMARY"
if grep -q '^provider .* circuit open after ' publication-diagnostics.log; then
  echo '::warning::Provider circuit open. Remaining catalogs for that provider were skipped until the next acquisition.'
  grep -E '^provider .* circuit open after |provider_circuit_open \(skipped\)$' publication-diagnostics.log | sed 's/^/- /' >> "$GITHUB_STEP_SUMMARY"
fi
if grep -Eq '^catalog no-intro/[^ ]+: terms_(acceptance_required|changed|acceptance_rejected)$' publication-diagnostics.log; then
  echo '::warning title=DAT-o-MATIC terms review needed::Review the current upstream terms and the approved digest in NOINTRO_APPROVED_TERMS_SHA256.'
  printf '\n### DAT-o-MATIC terms review needed\n\nCompare the [current upstream terms](https://datomatic.no-intro.org/terms.html) with the approved digest in NOINTRO_APPROVED_TERMS_SHA256. See the acquisition diagnostics for the specific outcome.\n' >> "$GITHUB_STEP_SUMMARY"
fi
