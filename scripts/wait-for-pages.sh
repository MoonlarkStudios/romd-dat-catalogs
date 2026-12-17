#!/usr/bin/env bash
# The upload result can precede the artifact listing used by deploy-pages.
# Never deploy an artifact left over from an earlier attempt of this run.
set -euo pipefail

name="github-pages-$GITHUB_RUN_ATTEMPT"
endpoint="repos/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID/artifacts?name=$name"
[[ "$ARTIFACT_ID" =~ ^[1-9][0-9]*$ ]] || { echo 'Missing Pages upload receipt' >&2; exit 1; }

for delay in 0 2 4 8 16 30; do
  if (( delay )); then sleep "$delay"; fi
  if ! result=$(gh api "$endpoint"); then
    continue
  fi
  if jq -e '.total_count == 0 and .artifacts == []' <<<"$result" >/dev/null; then
    echo "Waiting for $name (upload $ARTIFACT_ID)"
    continue
  fi
  if jq -e --arg id "$ARTIFACT_ID" --arg name "$name" '
    .total_count == 1 and (.artifacts | length) == 1 and
    (.artifacts[0] | (.id | tostring) == $id and .name == $name and .expired == false and .size_in_bytes > 0)
  ' <<<"$result" >/dev/null; then
    echo "Verified Pages artifact $name (upload $ARTIFACT_ID)"
    exit 0
  fi
  echo "::error::Unexpected Pages artifact for $name. Expected only upload $ARTIFACT_ID."
  exit 1
done

echo "::error::Upload $ARTIFACT_ID did not appear as $name. Start a new publication and check mirror expiry."
exit 1
