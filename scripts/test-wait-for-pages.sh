#!/usr/bin/env bash
# Exercise the real jq conditions offline. Never invoke the GitHub CLI or sleep.
set -euo pipefail
cd "$(dirname "$0")"
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
export GITHUB_REPOSITORY=example/data GITHUB_RUN_ID=123 GITHUB_RUN_ATTEMPT=2
export ARTIFACT_ID=456
export scratch

gh() {
  [[ "$*" == 'api repos/example/data/actions/runs/123/artifacts?name=github-pages-2' ]] || return 1
  echo call >> "$scratch/calls"
  local artifact='{"name":"github-pages-2","id":456,"size_in_bytes":100,"expired":false}'
  case "$scenario" in
    delayed)
      case $(wc -l < "$scratch/calls") in
        *1) return 1 ;;
        *2) echo '{"total_count":0,"artifacts":[]}'; return ;;
      esac ;;
    missing) echo '{"total_count":0,"artifacts":[]}'; return ;;
    duplicate) echo "{\"total_count\":2,\"artifacts\":[$artifact,$artifact]}"; return ;;
    wrong_id) artifact=${artifact/456/123} ;;
    wrong_name) artifact=${artifact/pages-2/pages-1} ;;
    expired) artifact=${artifact/false/true} ;;
    empty) artifact=${artifact/100/0} ;;
    malformed) echo 'invalid'; return ;;
  esac
  echo "{\"total_count\":1,\"artifacts\":[$artifact]}"
}
sleep() { :; }
export -f gh sleep

check() {
  export scenario=$1
  local status=0
  : > "$scratch/calls"
  bash wait-for-pages.sh > "$scratch/log" 2>&1 || status=$?
  if [[ "$status" != "$2" ]] || (( $(wc -l < "$scratch/calls") != $3 )); then
    echo "Unexpected lookup result for $scenario" >&2
    cat "$scratch/log" >&2
    exit 1
  fi
}

check visible 0 1
check delayed 0 3
check missing 1 6
for scenario in duplicate wrong_id wrong_name expired empty malformed; do check "$scenario" 1 1; done
ARTIFACT_ID='' check no_receipt 1 0
echo 'Pages artifact checks passed'
