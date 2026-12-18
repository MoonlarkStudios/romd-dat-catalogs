> Current reader contract: new tooling publishes DAT-only schema 3 definitions.
> ROMD now owns application reference data. Use `distribution catalogs` for
> discovery and coordinate ROMD's pinned reader before updating the live workflow.
> Historical publication evidence below describes the earlier reference-data format.

# Signed catalog deployment

The companion repository contains Go tooling, workflows, fixtures, and platform
identities. The separate public data repository
`MoonlarkStudios/romd-dat-data` contains complete, uncompressed DAT documents at
stable paths, for example `redump/psx/discs.dat`. Git retains older versions.
There is no automated trimming or history rewriting.

The [live mirror](https://moonlarkstudios.github.io/romd-dat-data/) serves
signed No-Intro and Redump catalogs and a synthetic fixture. The
[feed](https://moonlarkstudios.github.io/romd-dat-data/feed.xml) announces
changes. See [publication recovery](#publication-failure-and-pause) for a
missed deployment and [monitoring](#independent-mirror-monitoring) for expiry alerts.

## Initial synthetic migration (September 2026)

The first rollout published only the hand-authored fixture. PSX mirroring
followed [separate qualification](redump-psx-qualification.md).

The [migration run](https://github.com/MoonlarkStudios/romd-dat-data/actions/runs/34016250699)
and [ordinary unchanged run](https://github.com/MoonlarkStudios/romd-dat-data/actions/runs/34016317753)
both passed. Independent local verification reused the old site's pinned root
and TUF cache: metadata advanced from 3001 to 3002 to 3003. The second publication
kept data commit `867713188e3360334785dd13ef76aea4ade0cb57` unchanged. Its only
DAT is `synthetic/console/standard.dat` (411 bytes, SHA-256
`86ac64a0c11c1c8f2c864fc57589de00d5dba85821c8a495034e463248bd68e9`).
The candidate reader verified the new public URL; RSS bytes matched the verified
TUF feed target. No Releases or recovery archives were created in the data repo.

This proves synthetic Git-backed publication and site migration, not public
Redump acquisition or a new ROMD UI/activation/hardware acceptance run. The
existing private ROMD demo configuration was not changed.

## Shared reference-data publication

The initial data workflow pinned tooling revision
`19f983c0e58d62e7f97ba8bf860c6d1a8c289fde`. The
[initial reference-data run](https://github.com/MoonlarkStudios/romd-dat-data/actions/runs/34039634452)
and [restoration/unchanged run](https://github.com/MoonlarkStudios/romd-dat-data/actions/runs/34039736902)
both passed, advancing signed metadata to versions 3004 and 3005. Independent
verification reused the existing root/cache and confirmed that public
[reference-data.json](https://moonlarkstudios.github.io/romd-dat-data/reference-data.json)
matched its TUF target, the signed index definitions, and restored local state.

That initial snapshot contained one system (PSX), its catalog definition, and 15 company
identities. Its SHA-256 is
`95268b885395daa596a7561f7d714b39916e65a42bac25d106c47f1289aa86bd`.
It stayed identical on the second run, with no additional data-repository
commit. The synthetic candidate also passed independent reader verification.
PSX acquisition remains disabled; this publishes reference data, not a PSX DAT.

The [complete seed publication](https://github.com/MoonlarkStudios/romd-dat-data/actions/runs/34040934356)
passed at metadata version 3006, using tooling
`249ac9dd0bb25fd9ba2faf9eb9795ab963a16226`. The schema-2 snapshot has 56 systems,
15 companies, 20 regions, and 16 languages, including ROMD's existing aliases
and IGDB mappings. It is 9,651 bytes with SHA-256
`a0f539d85ed9db1619ce1e44574a1973436070769e23afcad3027ba0cf0cbd4f`.
The metadata-only reader reused the existing bootstrap root and client cache,
verified the new signed index, and confirmed byte equality with the public
reference-data alias. The workflow also verified deployed signatures and full
restoration. Only the synthetic catalog is available; the PSX definition is not
a published PSX document. ROMD's shared-data consumer/UI remains a separate
acceptance checkpoint.

## Development and verification

Run `mise trust`, `mise install`, then `mise run check` (race tests, vet,
formatting, actionlint/ShellCheck, and builds). Git must also be available;
new lifecycle tests exercise real local Git commits without network access.
Go and validation tool versions are pinned in `.mise.toml`. `mise run smoke`
exercises the unsigned local publisher. No Python runtime is needed.

## Data and trust contracts

Only changed extracted DAT bytes produce a data commit. ZIP repackaging, check
timestamps, signed metadata renewal, and failed acquisition produce no DAT
change. The workflow exports only current documents, compares the Git index,
and commits/pushes only if that index changed. Store DATs without Git LFS or
text conversion (`*.dat -text -filter` in the data repository's `.gitattributes`).
Git's own internal object compression is independent of the raw documents served
to clients.

Signed catalog format `romd-signed-catalog-2` binds every current document's
length and SHA-256 to a raw GitHub URL containing a full 40-character commit ID:
`https://raw.githubusercontent.com/OWNER/DATA_REPO/COMMIT/redump/psx/discs.dat`.
Branch URLs, short commits, query strings, and fragments are rejected. The data
commit is pushed and all referenced raw documents are downloaded/hash-verified
before Pages advances. Never force-push or rewrite data history: that could
break URLs in previously signed indexes. No historical browsing or publisher
rollback service is a beta requirement. ROMD owns its installed active document
locally and validates/reviews each update before activation.

The data repository's Pages site publishes the signed index and RSS using the existing pinned trust root
and [go-tuf/v2](https://github.com/theupdateframework/go-tuf). Clients verify the
root chain, signatures, expiry, cached versions, and exact document hash/size.
The root is supplied independently; never use trust-on-first-use. Preserve the
client cache for rollback detection. Old `ae48371` candidate readers understand
only format 1 and must be rebuilt from this Git-format implementation before
cutover. The `candidate.json` contract consumed by ROMD does not change. Older
readers fail closed; they do not activate an unverified update.

Root metadata expires after one year; targets after 30 days; snapshot after
seven days; timestamp after 48 hours. Daily runs renew signatures even when DAT
bytes are unchanged. Latest-only RSS keeps one content-change event per catalog
with a stable GUID across unchanged checks. RSS is a notification hint; clients
reconcile against the verified full index. The plain `/feed.xml` is not a trust
entry point. Historical feed browsing is not provided.

## Configure the Git-backed workflow

The implementation is a reusable `publish-synthetic.yml` workflow in the tooling
repository. A small caller in the data repository owns manual/daily triggers.
Both the workflow reference and tooling checkout are pinned to the same full
reviewed commit. [GitHub reusable workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations)
run in the caller's repository context: data commits, Pages artifacts/deployment,
RSS, variables, and the online signing secret all belong to the data repository.
The ordinary `GITHUB_TOKEN` writes that repository; no cross-repository token or
`DAT_DATA_REPOSITORY` variable is needed. Tooling checkout credentials are not
persisted. The offline root key remains outside CI.

The canonical site is
`https://moonlarkstudios.github.io/romd-dat-data/`, with RSS at `/feed.xml`.
The tooling-repository site is the old prototype and no longer renews its
metadata. Its old Releases remain intact; the old RSS URL is not redirected.
Use the data site for new clients. The steps below document the completed
cutover and remain the procedure for an equivalent future site move.

Before deploying the cutover:

1. Initialize the public data repository's `main` branch using
   `templates/data-repository/`, including `.github/workflows/publish.yml` and
   `.gitattributes`. The caller is pinned to the reviewed tooling implementation;
   update both SHA pins together on every upgrade. Include `actions: read` in
   the caller so deployment can inspect the upload. Configure Pages to deploy
   through GitHub Actions and permit the pinned reusable workflow and actions.
2. Restore the existing online role keys into the data repository's
   `TUF_ONLINE_KEYS` repository secret from private custody. Preserve the exact
   committed public root chain. Rebuild deployed Go candidate readers for
   signed format 2. Do not generate a new root or expose root private keys.
3. Stop the old tooling-site publisher and wait for any active run to finish.
   Complete the move before its 48-hour timestamp expires. The reusable
   workflow replaces the tooling repository's former standalone scheduler.
4. Dispatch **the data repository's** `publish.yml` with `bootstrap=false` and
   `migration_site=https://moonlarkstudios.github.io/romd-dat-catalogs`.
   Migration is accepted only when the new site's timestamp returns HTTP 404.
   It verifies the old site's root chain, freshness, index, and latest data,
   then publishes a metadata version greater than that verified old version.
   HTTP errors, an existing destination, or expired old metadata fail closed.
5. Verify the new site's deployed signatures, exact version, and DAT hashes.
   Update ROMD's configured Site and RSS subscriptions to the canonical data
   site. Carry forward the existing pinned root and verified TUF cache when
   moving clients; ROMD's cache directory is site-specific, so plan that cache
   transfer before enabling its new location. Do not reset trust to bypass
   expiry or rollback checks. The old RSS URL does not redirect automatically.
6. On subsequent manual runs leave `migration_site` empty and `bootstrap=false`.
   Daily runs always use these normal settings and restore only from the data
   site's verified index. Set `DAT_PUBLISH_ENABLED=true` in the data repository
   for the daily schedule. `SYNTHETIC_PUBLISH_ENABLED` is no longer consulted.
7. Keep `REDUMP_PSX_PUBLISH_ENABLED` absent/false until public redistribution
   is qualified. Synthetic catalogs can validate the site migration first.
   No new upstream DATs belong in the data repository before qualification.

`bootstrap=true` is only for a new independent deployment with an absent site;
it is mutually exclusive with migration. The existing deployment must migrate.
The initial migration can read the old signed format-1 recovery archive;
subsequent runs fetch only latest DATs from signed format-2 commit URLs. Routine
runs create no Releases or recovery archives. Existing Releases remain intact
for old references. Legacy `stage --release-base` supports local demo bundles
only and is not called by this workflow.

The preparation job restores authenticated state and logs each catalog as
acquisition starts. Its 80-minute budget accommodates up to 32 sequential
two-minute provider deadlines plus verification and staging. Provider pacing
and the once-daily acquisition schedule stay unchanged. Preparation pushes
changed DATs, signs the index and feed, verifies the public commit URLs and
uploads the Pages artifact. The deployment job has its own 20-minute budget,
read-only repository access and the permission to deploy Pages. It receives
no signing key. Both jobs use the same pinned tooling commit.

After deployment, the verifier checks the version, restores all DATs through
the signed index and compares the authenticated index digest with the staged
digest. Only then does it record the checkpoint in the job summary and log.
If a concurrent data push wins, start a fresh publication. Never force-push.

The data checkout includes history so `git count-objects -vH` in the run summary
can expose stored-object growth. This is a measurement, not a storage budget or
a precise GitHub quota reading. Also inspect current document sizes and actual
change frequency before broader coverage. No cleanup engine, bounded history,
or incremental patch format is introduced. Issue #12 tracks growth measurement.

## Dedicated No-Intro acquisition

The production caller sets `dedicated_no_intro` for routine acquisition.
No-Intro uses a separate GitHub-hosted `macos-15` job because its network
path differs from the Ubuntu publisher. This is an ephemeral hosted machine
with no fixed egress address. The job receives read-only repository access,
the catalog switches and the approved terms digest. It has no Pages environment,
write permission or online signing keys. Keep the No-Intro switches and
`NOINTRO_APPROVED_TERMS_SHA256` at repository scope.

The collector verifies the current directory against the pinned root before
using its cooldowns, then runs the same paced adapter and circuit breaker.
It uploads a one-day artifact in the data repository containing the input
files and a small manifest of their outcomes. The job logs and cookies stay
out of the transfer. The Ubuntu job restores the signed state independently,
downloads the exact artifact ID from this run, checks the manifest digest and
requires the same prior publication version and active catalog selection.
It verifies each digest and repeats No-Intro structure, identity and count
validation before publication. It constructs paths and source URLs locally.
An invalid handoff stops publication before signing. Individual acquisition
failures retain prior artifacts and remain visible to the freshness monitor.

For rollout or diagnosis, check that no provider run is active, then dispatch
[Check No-Intro runner connectivity](../.github/workflows/qualify-acquisition.yml)
on tooling `main`. It builds the reader on macOS, verifies the directory,
checks published cooldowns and makes one anonymous Genesis page request.
An HTTP 200 establishes reachability only. Verify all enabled acquisitions
and the signed directory after deploying the pinned caller. Inspect the
**Acquire No-Intro** job for transport details and the Ubuntu summary for
final catalog health.

If the macOS runner is unavailable, set the data repository variable
`DAT_NOINTRO_DEDICATED=false` before the next normal acquisition to use
Ubuntu with the same circuit breaker. Remove that override to restore
separate acquisition. There is no automatic second sweep after a failed
handoff. Metadata renewal and checkpoint recovery always bypass collection.
Bootstrap and migration retain the original single-runner acquisition path.

## Metadata renewal

The data caller runs normal acquisition once a day. A separate four-hour
schedule invokes the same serialized publisher with `renewal=if-due`.
Both schedules respect `DAT_PUBLISH_ENABLED`. The check uses the currently
trusted timestamp and signed directory. With more than 18 hours left it exits
before downloading DATs, signing or deploying. That window allows another
four-hour check before the 12-hour monitor warning.

When renewal is due, the publisher restores and checks the DATs from the
single immutable Git commit named by the signed index. It skips the providers,
synthetic updates, data checkout and push. It retains definitions, provider
health and check times, change events and URLs. The workflow requires the
next index to differ only by its publication version and the RSS digest to
stay the same. It checks the public assets and deployed version through the
normal verification path. A scheduled renewal warns that daily publication
is delayed. Investigate the last acquisition even if signatures renewed.

For a manual check, dispatch the data workflow with `renewal=if-due`.
Select `now` to rehearse an early renewal with still-valid metadata. Leave
bootstrap, migration and checkpoint inputs empty or disabled. Neither mode
accepts expired metadata. Follow [checkpoint recovery](#publication-failure-and-pause)
after expiry. Select `off` for regular acquisition or checkpoint recovery.

## Independent mirror monitoring

[Verify public DAT mirror](../.github/workflows/monitor.yml) runs in the tooling
repository every three hours and on manual dispatch. It has read-only access
and uses the same signed reader described below. Each runner starts with a
fresh cache and confirms a transient failure after 30 seconds in that cache.
A failed workflow alerts through GitHub Actions notifications. On a 12-hour
expiry warning, inspect both acquisition and renewal runs. If the site still
verifies, dispatch `renewal=if-due` before the deadline.

The **Check upstream freshness** job uses the authenticated directory from
that run. It makes no extra requests to providers. The summary lists failed
and stale catalog IDs per provider. An upstream alert can occur while Genesis
and the signed directory both verify.

- `provider_refresh_failed` means every active catalog for that provider
  failed its most recent acquisition. Investigate immediately, even if all
  retained files are usable.
- `stale_catalogs` means at least one active catalog has gone 36 hours
  without a successful check. This allows twelve hours of scheduling slack
  after the daily interval. Missing, malformed or future check times count
  as stale. A recent partial failure produces a warning.
- The monitor excludes explicitly paused catalogs, unpublished definitions
  and the synthetic fixture. Without a currently authenticated directory it
  reports no provider status. A verified directory with no provider catalogs
  fails the production freshness check.

Inspect the data workflow's last acquisition summary and
[transport diagnostics](catalog-refresh-resilience.md#reading-transport-diagnostics).
Respect provider cooldowns. Confirm recovery after a successful acquisition
and the next monitor run. An unchanged DAT can pass a fresh check. Metadata
renewal alone cannot clear the incident.

Both workflows depend on GitHub scheduling. To cover an Actions outage, run
the signed reader's `monitor` command on an always-on host with a scheduler
independent of GitHub Actions. It verifies the directory and fetches Genesis
through the same TUF and DAT checks as ROMD. It needs public HTTPS access, the
reviewed reader, the independently pinned public root, and a dedicated
persistent cache. The cache retains TUF rollback protection and the last
authenticated publication across runs.

```sh
catalog-reader monitor --check-providers --root /opt/romd-dat-mirror-monitor/1.root.json \
  --site https://moonlarkstudios.github.io/romd-dat-data \
  --cache /var/lib/romd-dat-mirror-monitor \
  --catalog no-intro/genesis/standard --name 'Sega - Mega Drive - Genesis'
```

Each run emits one JSON report. `verified` covers the current signed directory
and the downloaded DAT. `lastVerifiedPublication` and `secondsUntilExpiry`
describe the last authenticated directory when the current fetch fails.
`upstreamHealth` and `lastUpstreamSuccess` come from the current signed catalog.
The `providers` object groups active and paused counts, failed IDs, stale IDs,
the oldest valid success and any alert by provider. Freshness uses the signed
`lastSuccessfulCheck` for each catalog. The `--check-providers` flag also exits
nonzero on a provider alert or an empty verified provider set. Without it,
the monitor still reports provider status and retains its mirror-only exit
policy. The systemd template enables the flag.

The reader retries transient HTTP errors within each run. An exhausted first
check records a mirror failure without sending a mirror alert.
Two consecutive failed checks, authenticated expiry within 12 hours, or a TUF
expiry rejection set `alert` and exit nonzero. The failure count stops at two
and resets after successful verification. Configuration and cache I/O errors
also exit nonzero.

On Linux, install the reviewed reader and public root in
`/opt/romd-dat-mirror-monitor/` and the
[systemd service](../templates/monitor/romd-dat-mirror-monitor.service) and
[timer](../templates/monitor/romd-dat-mirror-monitor.timer) in
`/etc/systemd/system/`. The service keeps its state in a private
systemd-managed directory. Point the service's `OnFailure=` drop-in or your
monitoring system at an existing operator notification route before enabling
the timer. Configure that receiver to group repeats under the same incident.

```sh
sudo systemctl daemon-reload
sudo systemctl start romd-dat-mirror-monitor.service
journalctl -u romd-dat-mirror-monitor.service -o cat -n 20
sudo systemctl enable --now romd-dat-mirror-monitor.timer
```

Check that the first journal report verifies the current publication. Keep the
cache when updating the binary. For an expiry alert, inspect the scheduled
publishing run and restore regular publication before the verified deadline.
Use the checkpoint recovery below if the metadata already expired.

## Publication failure and pause

If No-Intro exhausts a catalog's two-minute deadline, the log records
`catalog_timeout` and the batch continues. This includes time spent waiting
for admission, request pacing and retry backoff. Caller cancellation, invalid
configuration and local staging errors still stop the batch.

Provider failures are signed as failed health while keeping the last document
and its successful/change timestamps. Installed ROMD catalogs remain usable;
the reader can return a retained artifact for new subscription or update review while current signed metadata and artifact integrity still verify. Refresh health remains visible separately. Missing artifacts and trust, expiry, or integrity failures still block acquisition. A paused existing PSX catalog
is reported as `publication_paused`, without deleting its DAT. A never-enabled
catalog is not invented. Keep ordinary metadata publication enabled while
pausing acquisition. Previously public DATs remain in Git history.

Failures during restoration, signing, data push, public hash verification, or
Pages deployment are visible Actions failures. DAT commits can precede a
failed deployment. Ordinary acquisition can reuse unchanged DATs on retry.
A separate deployment job waits up to a minute in backoff for the
[Pages artifact listing](https://github.com/actions/deploy-pages/issues/451)
to show the upload. The name includes the workflow attempt. Only a single,
nonempty, unexpired artifact with the expected name and upload ID is
eligible. On failure, inspect the upload and start a fresh publication.
A deploy-only rerun cannot reuse the previous attempt's artifact.
Run `bash scripts/test-wait-for-pages.sh` with jq for offline checks.
Pages never advances before public documents are verified. Metadata versions
advance by one from the authenticated restored version. A new independent
publication starts at 1. Moving repositories or rerunning a failed job therefore
cannot reset the sequence. All data-repository publications use one concurrency
group. There must be no simultaneous publisher at the old site during cutover.

The scheduled restore retries transient Pages failures with a bounded delay.
Retries switch to HTTP/1.1 because the Pages root probe has sometimes returned
HTTP 503 over HTTP/2. Every attempt performs the same trust and freshness checks.

If metadata expires during an outage, readers and scheduled restores fail
closed. To resume publication, use the checkpoint printed in the last
successful deployment verification summary. The checkpoint contains the
publication version, immutable data commit, signed index SHA-256, and UTC time
when verification succeeded. For an older deployment without a summary, confirm
the version, data commit and verification time from its successful Actions run,
and recover the corresponding index digest from that version's signed targets.
Confirm that the checkpoint describes the latest successful deployment, then
dispatch the data repository workflow with that checkpoint and leave bootstrap
and migration unset.

Recovery authenticates the deployed metadata chain as of the checkpoint time,
requires a currently unexpired root, and checks the exact index and immutable
data files. It signs the checkpoint's catalog and definitions at a higher
version using the current clock and the checkpoint's original DAT commit.
Recovery leaves the data branch untouched, including any DAT commits made by
an acquisition whose deployment failed. It verifies the immutable files
before deploying and uses the normal freshness checks afterward. Scheduled
runs and consumer reads use current-time verification.

After a successful recovery, dispatch an ordinary publication with empty
inputs to resume acquisition. Confirm the next verified checkpoint advances
again and check the provider summary. Manually dispatch the monitor to
verify the directory, Genesis and the renewed expiry from a fresh runner.

### DAT-o-MATIC terms approval

DAT-o-MATIC can present an acceptance form before an anonymous DAT download.
An operator must review and approve the current
[terms and privacy policy](https://datomatic.no-intro.org/terms.html) for the
publisher's scheduled use. Record the SHA-256 of the reviewed response bytes
in the data repository's `NOINTRO_APPROVED_TERMS_SHA256` Actions variable
after approval. The standalone publisher uses the same environment variable.

When DAT-o-MATIC prompts, the publisher checks the official document against
that digest before submitting the official form in the same anonymous session.
The session stays in memory for one publisher run. A missing or changed digest
requires operator review. The publisher retains the last working DAT in either
case and skips further No-Intro requests in that run. The Actions run summary
calls out terms failures. Workflow diagnostics distinguish
`terms_acceptance_required`, `terms_changed`, and `terms_acceptance_rejected`.

### Private key custody

Back up private signing keys in an access-controlled secrets manager and verify
that restored values exactly match the original files before publication. Keep
account names, vaults, item identifiers, recovery access, and operator-specific
backup locations in private operational records, outside this repository.

Preserve the exact JSON representation of each versioned public root and its
root and online key sets. Record root versions, expiry dates, and public-root
SHA-256 fingerprints with the private backup. These are TUF Ed25519 keys, not
SSH keys. Retain previous versions during rotation.

The root private key is for offline rotation only and must never be available
to CI. Only `online.json` supplies the `TUF_ONLINE_KEYS` Actions secret. Transfer
secret values through stdin or restricted private files, never command-line
arguments, chat, logs, or committed templates. CI must not have access to the
root-key backup.


## Key rotation

Prepare a new key set locally using the old root private key:

```sh
./bin/distribution rotate --previous-root trust/1.root.json \
  --offline-key .keys/synthetic-initial/offline-root.json \
  --out .keys/synthetic-rotation-2
cp .keys/synthetic-rotation-2/public/2.root.json trust/2.root.json
```

The new root is signed by both the old and new root keys and replaces all online
role keys. Keep every versioned public root so an old client can traverse the
chain. Pause scheduled publishing, merge the new public root, update
`TUF_ONLINE_KEYS` from the new `online.json`, run and verify a manual publication,
then resume scheduling. Substitute the latest root/version for later rotations.
Never place the offline root key in CI. Old online keys are rejected by staging
after rotation; this is exercised by tests with an old pinned client root.


## Validation scope

Local tests exercise format-1 to format-2 migration with the same TUF cache,
destination-absence migration gates (including HTTP/network failures),
real local Git commits, unchanged ZIP repackaging, failed acquisition retention,
changed documents, older immutable URLs after branch advancement, latest-only
restoration, and immutable URL restrictions. Existing signature, wrong-root,
expiry, rollback, tampering, and candidate-binding tests remain.
These local tests complement the live synthetic runs recorded above. Neither
establishes public Redump redistribution or a new ROMD activation/hardware test.

Qualification status (2026-09-06): the current official redump.info site explicitly
permits metadata reuse. The standard PlayStation DAT is qualified for centralized
mirroring; see [scope, provenance, and evidence](redump-psx-qualification.md).
Enable only `REDUMP_PSX_PUBLISH_ENABLED` after deploying the reviewed tooling pin.
Do not infer qualification for No-Intro, restricted exports, BIOS, or other platforms.


## Gated No-Intro SNES slice

The reusable workflow also selects `no-intro/snes/standard` when
`NOINTRO_SNES_PUBLISH_ENABLED=true`. This scoped mirror was enabled after operator
approval on 2026-09-07 UTC; see the production evidence in the qualification record.
[Public-catalog reconciliation and operator redistribution approval](nointro-snes-qualification.md)
are recorded for this slice.
Definition availability is not publication authorization. A never-enabled
catalog is not invented; a paused existing catalog retains its DAT.

After qualification, update both data caller pins to the reviewed tooling commit
and use the existing once-daily/manual workflow. The anonymous official form
runs centrally, preserving all selected public entries. No credentials or new
secrets are required. Existing online role keys sign the catalog index and RSS;
root keys stay offline. Export writes `no-intro/snes/standard.dat` before signing
its exact immutable commit URL. ZIP changes alone do not commit DATs or notify
RSS; routine metadata renewal still occurs. Failures retain the last document.

Deploy compatible reader binaries before publishing the extended registry:
older strict readers reject the newly supported provider. No ROMD runtime code
is changed by the publisher PR; review the signed candidate contract described
in the qualification document.


## No-Intro rollout walkthrough

The reader is the `distribution` executable built by this repository. It verifies
TUF metadata, reads shared reference data, and downloads a system-bound candidate
for ROMD. Older builds reject the newly supported `no-intro` provider or its
hyphenated Git paths. Even a disabled catalog definition enters the shared signed
registry, so reader deployment precedes the publisher pin update. No schema,
root-key, or ROMD database migration is required by this change.

1. **Review and merge the tooling change when authorized.** Record its actual
   reviewed commit on `main`; a squash merge may have a different SHA from the PR
   head. Build that revision with `mise install` and `mise run check`.
2. **Hand the reader contract to the ROMD application owner.** Package/deploy the
   resulting `bin/distribution` wherever ROMD runs `catalogs` or `candidate`.
   If a consumer implements verification itself, it must accept the new registry
   provider and immutable path. Preserve its independently pinned public root,
   existing TUF cache, publisher identity, and installed DATs. Never reset cached
   metadata versions to make an update pass. The candidate output contract stays
   `candidate.json` plus byte-exact `candidate.dat`, with shared `systemId: snes`.
   The application owner confirms its configured reader was replaced and current
   PSX/reference-data checks still work; publisher CI cannot establish deployment
   inside ROMD. No application checkout is edited by this publisher task.
3. **Review and deploy the data caller pin.** Update both its reusable-workflow
   reference and `tooling_ref` to the same reviewed tooling commit. Merge the data
   PR only after compatible readers are in place. Keep SNES disabled for this
   first run if a separate metadata-only compatibility check is useful.
4. **Enable the approved SNES slice and run one publication.** Set only
   `NOINTRO_SNES_PUBLISH_ENABLED=true` in the data repository and invoke the
   existing workflow, with bootstrap false and migration site empty. Existing
   online keys and root metadata are reused. The workflow restores authenticated
   state, downloads centrally, commits the uncompressed DAT before referencing it,
   signs the new index/RSS, verifies public hashes, deploys Pages, and restores the
   deployed result to verify its signature chain. It must advance existing metadata
   versions. The normal daily schedule then uses the same path.
5. **Verify the client-facing result before calling the slice live.** Use the
   updated reader's `catalogs` and `candidate --catalog no-intro/snes/standard
   --name 'Nintendo - Super Nintendo Entertainment System'` against the existing
   Pages URL and pinned root, using its normal cache and a fresh output directory.
   Check system `snes`, the published document hash/size, and a full immutable Git
   commit URL. Confirm RSS's corresponding content event. A second unchanged run
   must keep the DAT commit/content event; metadata signatures may renew. ROMD's
   preview/approval/activation acceptance remains owned by the application work.

The operator approved this rollout, and both publisher PRs are merged. SNES is
enabled and the signed public catalog independently verifies with the rebuilt
reader; see [production evidence](nointro-snes-qualification.md#evidence-and-acceptance-boundaries).
Deployment of that reader inside ROMD and application activation acceptance remain
with the application owner. No new signing keys or credentials were needed.
