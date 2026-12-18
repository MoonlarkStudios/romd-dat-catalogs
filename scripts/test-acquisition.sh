#!/usr/bin/env bash
# Exercise both workflow wrappers offline, with no upstream or GitHub access.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
cd "$scratch"
mkdir bin
cat > bin/publisher <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$@"
STUB
chmod +x bin/publisher
while read -r name; do
  export "$name=false"
done < <(sed -nE 's/^  ([A-Z0-9_]+_ENABLED): .*/\1/p' "$root/.github/workflows/publish-synthetic.yml")
export GENESIS_ENABLED=true
bash "$root/scripts/publish-with-no-intro.sh" --output state > args
paste - - < args > pairs
test "$(grep -c '^--catalog[[:space:]]' pairs)" -eq 1
grep -q '^--catalog[[:space:]]no-intro/genesis/standard$' pairs
jq -r 'keys[] | select(startswith("no-intro/"))' "$root/definitions/catalogs.json" | sort > expected
awk '/^--(pause-)?catalog/ { print $2 }' pairs | sort | diff -u expected -

export GITHUB_STEP_SUMMARY="$scratch/summary"
: > publication-diagnostics.log
bash "$root/scripts/report-acquisition.sh"
test ! -s summary
cat > publication-diagnostics.log <<'LOG'
catalog no-intro/gb/standard response: {"stage":"selection","transport":{"phase":"connect","kind":"timeout","elapsedMs":30001}}
catalog no-intro/gbc/standard response: {"stage":"selection","transport":{"phase":"connect","kind":"timeout","elapsedMs":30004}}
provider no-intro circuit open after 2 consecutive catalogs (connect/timeout)
catalog no-intro/gba/standard: provider_circuit_open (skipped)
LOG
bash "$root/scripts/report-acquisition.sh" > annotations
grep -q '::warning::Provider circuit open' annotations
grep -q '2 failed, max 30004 ms' summary
grep -q 'no-intro/gba/standard: provider_circuit_open (skipped)' summary
echo 'Acquisition workflow checks passed'
