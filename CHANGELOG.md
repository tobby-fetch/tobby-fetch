# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html)
starting with `v0.1.0`.

## [Unreleased]

## [0.7.1] - 2026-12-04

A corrective release over 0.7.0. It brings the password policy of local
accounts — secure by default, every rule configurable, existing passwords
keep working — closes a bypass of the vulnerability-database trust rule,
and fixes the defects found while rehearsing real use cases: a signed Helm
chart that could not be imported, a relative `state.root` that left every
image unscanned, large upstream signatures dropped, a state root on a
volume Tobby does not own, and refusals that were reported as absences or
as nonexistent versions.

### Security

- **Local-account passwords now follow a password policy, secure by
  default** (`auth.password`, FR-075). A new password must count at least
  15 characters (NIST SP 800-63B rev. 4 floor for a single factor), mix 3
  of the 4 character classes unless it is a passphrase of 24 characters or
  more, use at least 6 distinct characters and not contain the account
  name; an optional `forbiddenFile` refuses a breached-password list. The
  rules apply on every surface that sets a password — `tobby user add |
  passwd`, `tobby quickstart`, `/admin/accounts`, `/account` and their API
  mirrors — and a refusal answers the new `TBY-AUTH-020`, naming every
  broken rule. Every rule is configurable; lowering one below its default
  is logged at startup.
- **Existing passwords below the policy are flagged at sign-in.** They
  still work, but the account is bannered in the UI until its password is
  changed, marked on `/admin/accounts` and in `tobby user list`
  (`weakPassword`), logged at sign-in and named at every startup.
- **`scan.dbRepository` no longer bypasses the database trust rule**
  (B-100). Only a signed, verified `tobby-system` recipe outside every
  trust scope supplies the vulnerability database. When no admitted
  delivery was found, the direct read of the repository's schema tag
  loaded the very database that rule had just refused. A repository that
  any recipe record names is now held to the same rule; only a database
  imported on its own is still read that way.

### Fixed

- **No image was scanned when `state.root` was relative** (B-101). With
  `state.root: ./state`, the scanner's database and per-scan layout were
  handed to Trivy as relative paths, while Trivy runs from its private
  home: every scan failed with `TBY-SCN-007` ("--skip-db-update cannot be
  specified on the first run"). The scanner's work directory and
  `scan.trivy.path` are now made absolute. The task screen also shows the
  scanner's own error under a failed scan, instead of only stating that
  the image could not be scanned.
- **A signed Helm chart could not be imported** (B-097). `helm push` of a
  signed chart adds the provenance file as a layer of its own, and some
  publishers list it first (cert-manager on quay.io). The chart dependency
  check read the first layer as the chart archive and failed with
  `TBY-SRV-001` ("chart layer is not a gzip archive"). The archive is now
  the one layer of the Helm content media type, wherever it sits. A chart
  with no content layer, or with several, is refused with an explicit
  message. The chart is still copied bit-exactly, provenance included.
- **Tobby starts on a volume root it does not own** (B-102). On a freshly
  formatted block volume (Ceph RBD, EBS, Longhorn) the root belongs to
  `root` and `fsGroup` only changes its group, so narrowing the state
  root to `0700` failed with `operation not permitted`: the pod
  crash-looped before `TBY-AUTH-001`, and `tobby user add --state-root`
  failed the same way. An existing directory Tobby cannot narrow because
  another account owns it is now used as found, with one structured
  warning naming its owner, its mode and the remedy (`chown` to the
  instance's uid, or a dedicated volume mounted with `fsGroup`). A
  directory every account of the host may write into is still refused,
  sticky bit or not. Secret files stay `0600` and the directories Tobby
  creates stay `0700`. No `chown` is needed before the first start any
  more.
- **A vulnerability database that is present but refused is no longer
  reported as absent** (B-100). When the database in the store was
  delivered by a recipe the scanner does not accept it from
  (`tobby-system` admitted under a trust scope, not verified, or another
  recipe), the banner said the store held no database. The banner, the
  report and the `block` refusal now carry the new `TBY-SCN-009`, which
  names the recipe and the scope and states the remedy: sign
  `tobby-system` with a trusted key and keep it out of every trust scope.
  `TBY-SCN-003` now means only that no database is in the store. The same
  applies to a scanner binary delivered through such a recipe: the
  `TBY-SCN-001` detail says it is present but refused, instead of "not in
  the store yet".
- **Large upstream signatures and attestations are copied again**
  (B-099). Artifacts over 4 MiB, such as the 8.1 MiB SBOM attestation
  bundle Cilium publishes for `quay.io/cilium/cilium:v1.20.5`, were
  dropped with a warning in the log only. They are now bounded at 64 MiB
  per blob and 256 MiB per artifact and streamed to the store without
  being held in memory. An artifact that cannot be copied, whatever the
  reason, is recorded on the item's ingredient-signature verdict
  (`not_copied` in the task JSON, in the `tobby sync` and import reports)
  instead of only in the log. Under `trust.requireIngredientSignatures`
  it still withholds the recipe.
- **A recipe in `recipe.tobbyfetch.dev/v1` gets a clear refusal**
  (B-098). Tobby 0.x reads `v1alpha1`; `v1` arrives with Tobby 1.0. A
  recipe or retriever declaring `v1`, or another version of the group
  this release does not read, was refused with a message suggesting the
  version did not exist. The message now says the version is recognised
  but not read yet, and that the document must be written as
  `recipe.tobbyfetch.dev/v1alpha1`. The recipe documentation states
  which version Tobby 0.x reads.
- **An intermittent test of the shared transport is stable** (B-096).
  The test bench compared the origin's accepted-connection count with
  the proxy's tunnel count before the origin had returned from `Accept`.
  It now waits for the counters to settle. Test-only change, no product
  impact.

## [0.7.0] - 2026-11-23

Milestone 7: finishing, documentation and acceptance. 0.7.0 is a regular
minor release; 1.0.0 will follow once the code, maintainability and
security audits are done and their main findings fixed. It brings the
consumption aids (mapping table exports, a generated K3s/RKE2
`registries.yaml`), a redacted diagnostic bundle, the supervision kit (signed OpenAPI document and
metrics reference, alert rules and a dashboard in the chart), a clock
plausibility check, a normative state directory with a tested rebuild,
scoped and bounded vulnerability exceptions with OpenVEX input, provenance
shown per repository with two hardening switches, the 7.3 hardening, and
the complete bilingual documentation.

**Breaking changes in this release:**

- **The recipe API group is `recipe.tobbyfetch.dev`, no longer
  `recipe.tobby.dev`.** The project owns `tobbyfetch.dev` and does not own
  `tobby.dev`. Every identifier derived from the old domain moves with
  it: the `apiVersion` of Recipe and Retriever documents
  (`recipe.tobbyfetch.dev/v1alpha1`), the reserved annotations
  (`recipe.tobbyfetch.dev/…`), the OCI annotation keys Tobby writes and
  reads (`dev.tobbyfetch.…`) and the `$id` of the published schemas. The
  version stays `v1alpha1` and nothing else in the format changes. There
  is no compatibility window: a document that still says
  `recipe.tobby.dev` is refused as an unknown `apiVersion`, and a file set
  or a vendored chart stored by an earlier build no longer carries the
  annotations this one looks for. To upgrade, replace `recipe.tobby.dev`
  with `recipe.tobbyfetch.dev` in every recipe, cookbook and Retriever,
  re-sign the recipes, and promote file sets and vendored charts again on
  an instance populated by v0.6.0 or earlier.
- **Scan exceptions are bounded** (R-15): every `scan.exceptions[]` entry
  of the instance configuration needs an `expires` timestamp and a
  `justification`; an instance whose configuration lists an exception
  without them refuses to start, naming the entry
  (`scan.exceptions[i] (CVE-…): expires is required …`). To upgrade, give
  every exception both fields — v0.6.0 already reads them. Exceptions
  carried by a Retriever (`v1alpha1`) may still omit `expires`: they apply
  and are reported as unbounded (`TBY-SCN-028`).
- **A trust root listed by a scope is reserved to it** (B-057): a root
  that at least one `trust.scopes[].roots` lists verifies only inside the
  scopes listing it. Outside every scope, and in a scope without `roots`,
  recipes verify against the default set — the roots no scope lists. A
  recipe outside every scope signed only by a key a scope lists is now
  refused with `TBY-SIG-001`, which names that root and its scope: add a
  root no scope lists for that content, or extend the scope's
  `repositories`. The former workaround, a catch-all `**` scope listing
  only the normal keys, is no longer needed.
- **API request bodies are decoded strictly** (NFR-023): unknown members
  and data after the JSON document are refused, and a body over its bound
  answers 413 `TBY-SRV-004` before it is parsed.
- **API request bodies must be declared `Content-Type: application/json`**
  (B-069): any other type, or none, answers 415 `TBY-SRV-005`. The CLI and
  the interface already send it; a script that posts JSON with `curl -d`
  needs `-H 'Content-Type: application/json'`.
- **`GET /api/v1/policy` requires the admin role**, like the
  `/admin/policy` screen it mirrors: `tobby scan exceptions --instance`
  needs an admin token.
- **The Helm chart refuses `config.registries.credentialsFile` while
  `registryCredentials` is enabled** (B-072), like `config.storage.root`,
  `config.state.root` and `config.server.addr`; it used to override the
  mounted credentials file silently. Use
  `registryCredentials.existingSecret` or
  `registryCredentials.dockerconfigjson`. With `registryCredentials` off
  the key is left to the operator.
- **One instance per state directory** (B-082, B-093): `tobby serve`
  holds an operating-system lock on its state directory for its whole
  life. A second `serve` on the same directory waits five seconds, then
  refuses with `TBY-CFG-001`; `tobby user add` and `tobby user passwd`
  refuse the same way while an instance runs, naming what to use instead.
  They used to write `accounts.yaml` under a running instance, which
  silently reverted the change at its next write — a password rotated
  from the host stayed valid. The lock falls with the process, so a crash
  leaves nothing to clean up.
- **A store follows its source's signatures** (B-081): signatures are
  copied on every synchronization and pushed on every promotion, for
  content already held too. A signature altered in a store is replaced by
  the source's at the next synchronization; the verification before each
  push is unchanged.
- **A media import is refused at the door on an instance that cannot run
  it** (B-077, B-079): without a `zone:`, or without a
  `destination.registry`, `POST /api/v1/media/import` and the Media
  screen's Push answer `TBY-CFG-001` before enqueuing or auditing
  anything; they used to answer 201 with a task bound to fail.

### Added

- **The embedded registry serves the OCI 1.1 Referrers API.**
  `GET /v2/<name>/referrers/<digest>` (with the `artifactType` filter and
  `OCI-Filters-Applied`) and the `OCI-Subject` header on a manifest PUT with
  a `subject`. Referrers stay as long as their subject is reachable and
  follow the garbage collector's existing rule otherwise. The upstream
  `distribution-spec` conformance suite, pinned, now passes unfiltered in CI
  on linux/amd64 and linux/arm64.
- **A FileSet reads as a FileSet** in the content browser and the API.
  RECIPE-SPEC §7.4 now reserves a manifest marker,
  `dev.tobby.recipe/kind: FileSet`, which the browser reads — on a
  manifest, or on the index of a multi-platform FileSet — as well as the
  marker of FileSets packed by `tobby fileset pack`. Display only: what is
  scanned is still decided by content (ADR-0017), what is trusted by
  signatures and pinned digests. An unmarked FileSet still reads as the
  image it is.
- **Consumption aids** (FR-065, 7.1): the source→destination mapping table
  of the recipes the store holds — FileSets included — exportable as CSV,
  JSON and Markdown, and a K3s/RKE2 `registries.yaml` generated from it (one
  mirror per source registry host, a `rewrite` onto the relocated path, `http`
  for a destination in `registries.insecure`, never a credential, byte-for-byte
  deterministic). Available on the recipe mapping screen, the new
  `/consumption` screen, `GET /api/v1/mapping`, `GET /api/v1/registries.yaml`
  (plus per-recipe forms and `?format=` on the existing mapping route) and
  `tobby consumption table|registries-yaml`. `consumption.registry` and
  `consumption.caFile` are live; without a registry the aids answer
  `TBY-AID-001`.
- **Scoped and bounded vulnerability exceptions** (R-15):
  `scan.exceptions[].scope` narrows an exception to a digest, a source
  repository (trust-scope globs, canonical form) and a recipe (`name` or
  `name@version`), criteria AND-combined; an exception whose scope
  excludes an item does not apply, and the report says so beside the
  finding (`TBY-SCN-026`). An expired exception re-blocks visibly: the
  report names it (`TBY-SCN-021`), a `scan.exception_expired` audit record
  names the item and the exception, and `tobby_scan_reblocked_items_total`
  counts it; `tobby_scan_exceptions{state,source}` counts active and
  expired exceptions at every scrape.
- **OpenVEX input** (R-15): `scan.vex[]` declares local OpenVEX v0.2.0
  documents with a mandatory `expires`; justified `not_affected`
  statements become exceptions scoped by their products (a product that
  cannot be bounded is skipped, never widened); an impact statement alone
  adds nothing; a document that cannot be read or validated refuses the
  start (`TBY-SCN-027`). The parser is strict, bounded and fuzzed
  (`FuzzParse`, run in CI with the other fuzz targets). Tobby reads VEX,
  it never produces or signs any.
- **The effective policy** (R-15): `GET /api/v1/policy`, the read-only
  `/admin/policy` screen and `tobby scan exceptions` (offline from the
  configuration, or `--instance` for a running instance's view, the
  Retriever's exceptions included) state the mode, the threshold, every
  exception with its origin, scope, justification, expiry and state
  (`active`, `expired`, `unbounded`), the VEX documents and the hardening
  switches.
- **Provenance per repository** (R-17, FR-098): every repository shows its
  class — `recipe` (with the managing recipes and the reduced-assurance
  marker), `unit-import` (a packed FileSet shown as packed on this
  instance) or `seed` (pushed through `/v2/`) — in the content browser and
  the API, and each tag its last vulnerability scan with the database age.
  `tobby_store_unmanaged_repositories{class}` counts the repositories no
  recipe manages; log records about a repository carry a `provenance`
  field.
- **Two hardening switches**, off by default (R-17):
  `hardening.disableUnitImport` refuses unit imports and FileSet packing on
  every surface, `tobby fileset pack` included (`TBY-POL-005`);
  `hardening.disableRegistryPush` makes the embedded registry read-only
  for every client and role, answering `DENIED` with `TBY-POL-006`. Both
  are stated at startup, in `tobby config dump`, on the screens they
  disable and in `tobby_hardening_enabled{setting}`; each refusal is a
  `hardening.refused` audit event naming the setting.
- **Input-validation reference** (NFR-023): every trust-boundary entry
  point with its bound, its decoder and its grammar check, in English and
  French; `TBY-SRV-004` refuses a body over its bound with 413.
- **Mutating API calls from a signed-in page** are accepted with the
  session cookie when they carry the session's anti-forgery token in
  `X-CSRF-Token` from the instance's own origin (NFR-012).
- **`trust.requireIngredientSignatures`** (FR-033, opt-in, off by default):
  every ingredient must carry a signature the applicable trust roots
  verify — the same scope resolution as a recipe, on the ingredient's
  canonical nominal repository; an ingredient inside an `allowUnsigned`
  scope is exempt — or its recipe is blocked whole with `TBY-SIG-001`,
  naming the ingredient and the fingerprints tried. Applied identically
  at synchronization, before every push, by `media verify` and by the
  media import. Shown in `tobby config dump`; the posture is logged at
  startup.

- **Diagnostic bundle** (R-30, FR-095): `tobby diagnostics bundle`, the
  administration screen **Diagnostics** and `POST /api/v1/diagnostics/bundle`
  produce one local archive — version and build, the configuration redacted as
  `tobby config dump` redacts it, a bounded window of recent log records
  (`diagnostics.logRecords`), the reports of the latest tasks
  (`diagnostics.tasks`), a metrics snapshot, the last integrity report, the
  state inventory, and a manifest with every digest. **Redaction fails
  closed**: every file is searched for the secrets the instance knows
  (configuration, secret files, state keys, credential-like environment
  variables, in clear and encoded) before anything is written, and a match
  aborts the bundle with `TBY-DIA-002`. Administrator only, audited
  (`diagnostics.bundle`), counted (`tobby_diagnostics_bundles_total`), and
  never sent anywhere.
- **Normative state directory** (R-27, FR-097): every writer of instance
  state takes its path from one documented, versioned layout, and
  `layout.json` records its version. At startup an unknown layout
  (`TBY-STA-001`) or a secret entry readable by every user of the host
  (`TBY-STA-002`; group access is tolerated for a Kubernetes `fsGroup`; on
  Windows, an access list granting Everyone, Users or Authenticated Users)
  refuses the start, and an identity entry missing after a restore is
  reported (`TBY-STA-003`). `tobby state inspect`, the **State** screen and
  `GET /api/v1/state` list the entries without their contents. The backup and
  rebuild procedure is documented and tested end to end (accounts, token,
  certificate fingerprint, import record, interval override).
- **Clock plausibility** (R-32, FR-096): at start and each time a medium is
  verified, the local clock is compared with the build time of the binary and
  with the medium's resolution time (`clock.skewTolerance`). An implausible
  clock is shown on a persistent banner, in the log, on the error output of
  `tobby media verify|import`, in `tobby_clock_implausible` and in the audit
  log (`clock.implausible`, `TBY-CLK-001`/`002`), and is available at
  `GET /api/v1/clock`. It warns and records; it corrects nothing and changes
  no verdict.
- **Supervision kit** (R-11): the metrics `tobby_sync_runs_total`,
  `tobby_sync_duration_seconds`, `tobby_sync_last_success_timestamp_seconds`,
  `tobby_sync_ingredients`, `tobby_sync_parallelism` and
  `tobby_server_certificate_expiry_timestamp_seconds`; the metrics reference,
  generated from the registry (`go run ./tools/metricsref`,
  `docs/metrics-reference.json`) with a freshness test; `openapi.yaml` and
  `metrics-reference.json` as signed release artifacts; and, in the reference
  chart and off by default, a `PrometheusRule`, the same rules as a plain
  rules file and an example Grafana dashboard (`alerting.*` and `dashboard.*`
  values), with `promtool` tests of every alert.

### Changed

- **`tobby sync --dry-run` names the trust scope of each recipe** in a new
  `SCOPE` column of its text output (`-` for the default set), as the JSON
  output already did; the emergency-path procedure relies on it.
- **`tobby fileset pack` marks what it packs** with
  `dev.tobby.recipe/kind: FileSet` beside `dev.tobby.fileset/packed`.
  Packing stays deterministic, but the same tree packed by this version
  gets a new digest; FileSets already pinned are unaffected.
- **The `diagnostics.*` and `clock.*` keys are now honoured**: they were
  accepted with their defaults and ignored.
- **`audit` records can carry a `detail`** (additive): the gap of an
  implausible clock, the code and member of a refused bundle.

- **Accessibility pass on the interface** (NFR-017, 7.1): audited in a real
  browser on the core screens, in English and French, in both themes. It
  fixed the search box, which showed no focus ring; the focus ring of the
  light theme (2.97:1, now 3.7:1 with a slightly darker light `--tobby-accent`);
  the accent-coloured text on tinted washes (`--tobby-accent-text` and the
  light `--tobby-success-text` darkened to 5:1); and low-contrast separators
  and decorations. **If you override these tokens with `ui.themeOverride`,
  your override still wins**; check it against the new
  [Theming](website/src/content/docs/docs/reference/theming.md) page.
- **The kind a recipe declares prevails in the content browser**: a
  FileSet or OCI artifact a recipe declares reads as such in the listing, the
  filter and the detail screens, whatever the manifest looks like.
- **`TBY-SIG-001` explains a reserved key**: it names the configured root
  the signature does verify against, with its fingerprint, and the scope
  it is reserved to (optional parameters `reserved` and `reservedto`);
  with every root reserved it says so instead of "no trust root is
  configured".
- **Adversarial review of milestone 7, second pass: the effective policy
  is an administration document.** `GET /api/v1/policy` now requires the
  admin role, the floor of the `/admin/policy` screen it mirrors (FR-061):
  it describes the instance's configuration, the local paths of its
  OpenVEX documents included. The exceptions applied to an item stay
  visible to a viewer in that item's scan report. `tobby scan exceptions
  --instance` needs an admin token.
- **The sign-in page states an unreachable identity provider** in plain
  words beside `TBY-AUTH-016`; local sign-in still works and the provider
  button stays a link that retries (R-20).
- `Referrer-Policy` is now `same-origin` and the UI's CSP uses
  `base-uri 'none'`. A mutating API call with only a session cookie
  answers 403 `TBY-AUTH-004` instead of 401. Invalid token-creation and
  password-change bodies answer 422 `TBY-VAL-001` instead of 500. The task
  log follow returns at most 1 MiB per call.

### Fixed

- **A plan counts a recipe whose version alone moved** (B-092): a new
  version of a recipe naming the very same pinned ingredients moves no
  content, and a synchronization still stores the new recipe and its
  signature for the zone below. `tobby sync --dry-run` answered
  `up-to-date`, exit `0`, over that run, so a pipeline gating on exit `5`
  never triggered it. The plan now reports the recipe's own status
  against the local store (`status` on each recipe: `new`, `outdated`,
  `up-to-date`), counts them in the totals (`recipes_new`,
  `recipes_outdated`) and answers `changes-planned`. The text report gains
  a `STATUS` column in the recipes table, between `RESOLVED` and
  `SIGNATURE`: a script reading that table by column position must be
  adjusted — `--output json` is the stable form.
- **Windows: two writers committing the same blob both succeed**
  (B-095): two ingredients of one synchronization sharing a layer, or two
  pushes of the same content, could fail with `Access is denied` — the
  second rename onto a blob another handle held open was refused. A blob
  already present at its content-addressed path is now the commit.
- **A re-signed recipe or ingredient reaches every zone** (B-081): a
  signature added upstream to a digest a store already held was never
  copied, nor pushed to a destination already holding the content, in
  either cosign layout. After a key rotation the plan said `verified`
  and the push refused with `TBY-SIG-001`; re-signing needed a new
  version. Re-signing in place now crosses stores, registries and media,
  air gap included, and a cycle with nothing new still writes nothing.
- **A certificate adopted from the Network screen survives a restart**
  (B-083): an instance that started self-signed went back to its
  self-signed certificate at the next start, while the screen said the
  replacement was in effect. An adopted pair is now preferred while it
  loads and has not expired; the start log names the source used.
- **`tobby serve` exits 0 when the grace period expires** (B-094): a
  connection still open at the deadline made it return `draining http
  server: context deadline exceeded`, exit non-zero and audit the stop as
  a failure, without closing anything. It now logs a warning, closes what
  is left and stops cleanly (FR-093).
- **The running-instance guard holds under self-signed TLS** (B-093): it
  probed a URL the default client refused, so `tobby store verify` ran
  against a live self-signed instance. It now reads the state lock.
- **`POST /api/v1/tokens` answers 409 and 422, not 500** (B-085): a name
  already taken answers 409 `TBY-AUTH-009`, an expiry in the past 422
  `TBY-VAL-001`. `TBY-AUTH-009` now reads "The name … is already taken",
  for accounts and tokens alike.
- **Helm chart under in-pod TLS** (B-084): with `config.server.tls` on,
  the probes stayed in HTTP and the pod restarted forever. The chart now
  sets `scheme: HTTPS` on the three probes and `https` on the
  ServiceMonitor; new value `metrics.serviceMonitor.tlsConfig`
  (certificate verification is skipped by default only for the
  self-signed case).
- **Helm chart: `storageClassName: "-"` follows the Helm convention**
  (B-086) and renders `storageClassName: ""`; it used to name a class
  called `-`, leaving the claim pending.
- **Helm chart: `syncMaxAgeSeconds: 0` removes only `TobbySyncStale`**
  (B-091); it also dropped `TobbySyncNeverSucceeded`.
- **The raw manifests deploy the current image** (B-087): they pinned
  `v0.3.0`. The chart version check now covers them.
- **A Retriever artifact with more than one layer is refused with
  `TBY-VAL-001`** naming the constraint (B-088), not a bare
  `TBY-SRV-001`.
- **`TBY-POL-004` quotes manifest digests** (B-089), the ones `crane
  digest` shows; it quoted the digest of the document layer.
- **A trust root whose `keyURL` does not answer is logged** (B-090): the
  cached key still stands in, with a warning naming the URL, the failure
  and the age of the cache.
- **`TBY-REG-003` names the configuration key that exists** (B-080): its
  action said to set `registries.credentials`; the key is
  `registries.credentialsFile`.
- **Media waivers are audited at every operation they are applied to,
  verification included** (B-073): the Media screen's Verify step,
  `POST /api/v1/media/verify`, `tobby media verify` and `tobby media slip`
  write a `media.override` success record (actor, origin, guard), like the
  import paths. A waived verification can open the serving gate, and it
  used to leave no audit record. Every such record carries
  `detail: operation=verify|import zone=… media=…`, so a Verify followed by
  a Push under the same waiver leaves two records, one per application.
- `tobby media import` refuses an instance with no `destination.registry`
  before it writes its operation log onto the medium (B-079); verification
  still needs no destination registry.
- `tobby media verify|import --help` states that the command line checks
  no role (audit actor `local`), lists exit code 1, and says the medium's
  operation log is written before verification (B-078).
- `tobby diagnostics bundle` and `tobby store verify` drive the running
  instance when `TOBBY_INSTANCE_URL` is set, without `--instance`, as
  `tobby scan exceptions` already did (B-074).
- OpenAPI: `trustScope` is described as the matching declared scope,
  verified or not (B-076); `GET /api/v1/media` and
  `GET /api/v1/media/verification` are documented as answering 200 on an
  instance with no zone (B-077).
- The chart comment on `config.mode` says what the chart does: it defaults
  to `passthrough` and refuses an empty value (B-075).
- **An image signed by its publisher with a key the zone does not know
  blocked its whole recipe at import** (B-062). An ingredient whose own
  signature did not verify against the zone's trust roots was refused
  before the push (`TBY-SIG-001`) — every image signed upstream
  (`registry.rancher.com/rancher/mirrored-pause`, `registry.k8s.io`,
  Chainguard…) as soon as a trust root was configured — while
  `media verify` had called the same delivery pushable. An ingredient's own
  signature is a consumer policy decision (RECIPE-SPEC §12.2): the recipe
  signature pins every ingredient digest. It is now copied along,
  verified for information and recorded — verified by a named root,
  present but not verifiable by this zone's trust roots, or none — on the
  task item, the resolution row, the `media verify` report (`ingredients`)
  and the log, and it never blocks, unless `trust.requireIngredientSignatures`
  asks for it, in which case every path applies the same rule.
- **Adversarial review of milestone 7: the diagnostic bundle, the state
  directory, the clock check and the release identities** (B-065, part).
  - The bundle scrubs and searches each member **whole, before** cutting it
    to its size bound; the log window, which must cut an oversized record
    before any bundle knows the secrets, marks the cut, and what precedes a
    mark is judged — the beginning of a known secret is redacted in the
    logs, and refuses the bundle (`TBY-DIA-002`) in a structured member from
    8 bytes on. A secret is also found base64-encoded inside a longer string
    at any of its three alignments (`base64("user:"+password)`), and bare
    JSON Web Tokens, `jwt=`, Azure `sig=` and `SAMLResponse=` are scrubbed.
    Find and scrub run one automaton over all the known values instead of
    one copy of the member per value form. One bundle is built at a time: a
    concurrent request is refused with the new `TBY-DIA-003` (HTTP 409),
    audited; the checked archive is streamed rather than assembled twice in
    memory. `tobby diagnostics bundle --instance` bounds the download and
    verifies the archive against its manifest, removing an answer that is
    not one.
  - The start refuses (`TBY-STA-002`) a state root, `tls/` or a directory
    under it holding a key that every user of the host can write to — or
    that is sticky and owned by another account — judged before the root is
    narrowed. On Windows the access list is read in full (object and
    callback allow entries, inherit-only entries skipped), against the
    rights that read or replace the file or change a directory's entries,
    for every principal that stands for the whole host (INTERACTIVE,
    ANONYMOUS LOGON, Guests, Domain Users, ALL APPLICATION PACKAGES… beside
    Everyone, Users and Authenticated Users); an access list that cannot be
    read refuses the start instead of passing. Keys under `tls/` are judged
    by the file a symbolic link points to, and whatever their extension
    (`.pem`, `.p12`…). A directory that lost `layout.json` but holds other
    entries is no longer adopted silently: its missing identity entries
    are reported (`TBY-STA-003`), and the layout record is created with
    `O_EXCL`, never written through a planted link.
  - The clock check keeps the latest medium resolution time seen since the
    start: an older or undated medium opened next no longer clears a gap
    already found, and a medium whose verification blocked is no anchor.
    Both anchors are judged again every five minutes, so a clock set back
    while the instance runs is caught and a clock put right clears the
    banner.
  - The published commands that verify the SBOMs and the integration kit
    pin the identity `release.yml@refs/tags/<version>` instead of any
    workflow of the repository, and a rehearsal of the release workflow is
    refused on a tag ref, so no rehearsal can sign a blob those commands
    accept.
- **A FileSet that arrived other than by a synchronization was only
  served after a restart** (B-058). `/files/` re-resolved its FileSets at
  startup and after a sync task, and never otherwise: a FileSet brought
  in by a unit import, a media or layout import, packed from the screen
  or the API, or pushed through `/v2/` answered 404 until the instance
  restarted. The served FileSets are now re-resolved after each of those
  tasks, before a pack returns, after a manifest is written to the
  repository of a declared FileSet through `/v2/` (a newer version pushed
  over a served one included), and — as a backstop, at most once per ten
  seconds per name — when a declared FileSet that is not served is asked
  for.
- **On the destination side, the FileSet cache was written before the
  medium was verified** (B-058, FR-054). The startup extraction wrote
  under `<storage.root>/meta/fileserve` from blobs no verification had
  checked, and a cache carried on the medium was served as found — the
  verification hashes blobs, not that tree. A destination instance
  holding a medium now writes nothing there while its media gate is
  closed, discards whatever cache the medium carries, and extracts from
  the verified blobs when the verdict opens the gate.
- **A store reset left its FileSets served** (B-059). The reset (FR-046)
  keeps `meta/`, where the extracted FileSet cache lives, so `/files/`
  kept serving FileSets whose blobs it had just removed. The cache is now
  discarded and the served FileSets re-resolved after every reset.
- **Rebuilding the FileSet cache was reported as altered bookkeeping**
  (B-060). `meta/fileserve` sat inside the media manifest's coverage, so
  a destination re-extracting it, or merely extracting into it, drew
  `metadata altered` and `uncovered` findings on the next verification.
  New manifests leave it out; a manifest written by v0.6.0 that lists it
  is still accepted, and those entries are ignored by the verification.
- **Requests arriving together for a FileSet about to be served could
  get a 404** (B-061). Only the first request for a declared FileSet not
  yet extracted waited for the resolution; the others answered 404 until
  it finished. Every concurrent request now waits for the same resolution
  (at most 30 seconds), including one already running in the background
  after a push or the opening of the media gate.
- **A miss on one failing FileSet re-extracted every failing FileSet**
  (milestone-7 review, A6). The lazy resolution of a request for a declared
  FileSet that is not served ran a full refresh, so N FileSets whose
  extraction fails cost N² extractions every ten seconds. A miss now
  resolves only the FileSet asked for, a digest whose extraction failed is
  retried after a backoff (10 s doubling up to 10 min) rather than on every
  miss — new content arriving by a task, a pack or a push still retries at
  once — and at most 64 requests wait on a resolution at a time.
- **B-057**: a trust root reserved to a scope verified recipes outside
  that scope too — `TrustPolicy.Decide` used the union of every root for a
  repository no scope covers.
- **A unit import records its provenance**: it was classed as seeded
  content, so its repository page and `DELETE /api/v1/content/{repo}`
  refused to remove it. Repositories imported by an earlier version stay
  classed `seed`.

- **Adversarial review of milestone 7, second pass: trust decisions
  without a key** (B-068).
  - Inside an `allowUnsigned` scope to which no trust root applies — every
    configured root reserved to other scopes, or none configured — a recipe
    carrying a signature was admitted as unsigned, while the same recipe in
    a scope with keys was refused. A present signature that no applicable
    root verifies is now refused with `TBY-SIG-001` everywhere —
    synchronization, plan, re-verification before a push, `media verify`,
    `store verify` — naming the reserved root that verifies it, if any;
    only a recipe that carries no signature at all is admitted unsigned.
    **Visible change:** such a recipe now needs a root that applies to its
    scope, or no signature.
  - An ingredient refused under `trust.requireIngredientSignatures`
    because every root is reserved elsewhere said "no trust root is
    configured" (the B-057 message, lost for ingredients). It now says
    every configured root is reserved, and names the reserved root its
    signature verifies against, as for a recipe.

### Security

- **An open media gate served the whole store, not what was verified**
  (B-063, FR-054). The verdict that opens the gate depended on the recipes
  only, so content no verified recipe reaches — an image or a FileSet
  version stored on the medium after its manifest was written, an
  inventoried file nothing reaches — was handed out by `/v2/` and
  `/files/`, never hashed; a FileSet with no pinned version resolved to the
  highest local tag, whoever had added it; and a medium listing no recipe
  read *pushable* and opened the gate on everything. The verification now
  computes the **served set** — what the pushable recipes reach, recipe and
  ingredient signatures included, every file re-hashed — and records its
  digest in the report; the gate serves that set and nothing else,
  read-only: tags resolve to the digest they were verified at, catalog and
  tag lists come from the set, FileSets resolve inside it, and anything
  else, writes included, answers `403` `TBY-MED-033`. A verification that
  clears nothing keeps the gate closed (`TBY-MED-034`). **Visible change:**
  on a destination instance, pushing to `/v2/` of the medium and pulling
  content no pushable recipe delivers are now refused.
- **A destination store without media manifest was served whole** (B-063,
  R9). The gate armed only when `meta/media.json` was present, so removing
  it served everything, carried FileSet cache included. An instance with a
  `zone:` whose store holds content is now guarded whether or not the
  manifest is there, and its verification blocks on `TBY-MED-001`.
  **Visible change:** a `zone:`-configured instance over a populated store
  without manifest no longer serves until a medium with a manifest is in
  place.
- **The Referrers API served forged indexes, and a read wrote to the
  medium** (B-064). The listing trusted `meta/referrers/`, bookkeeping whose
  alteration is only a finding: an invented subject, artifact type or
  annotations — a fake VEX document attached to a verified image, say —
  were served as is; and a GET with no index rebuilt and persisted one
  under `meta/` (on a read-only medium: a `500` and a full re-enumeration
  on every call). Every candidate is now re-read and kept only if its own
  payload hashes to its digest and names the subject, described from that
  payload; a read derives a missing index in memory and writes nothing; on
  a guarded instance the candidates are the verified manifests themselves.
  The index no longer stores annotations, and a subject is capped at 4096
  referrers (the PUT past the cap is refused before it is stored).
- **The FileSet extraction did not check what it read** (milestone-7
  review, A1). The manifest and the layers were applied as read from the
  store, so a blob replaced between the verification and the extraction —
  or before a re-extraction — was extracted as found. The manifest bytes
  are now checked against their digest and every layer stream against its
  descriptor's digest and size, and the extraction is discarded before it
  is committed when one disagrees.
- **A FileSet cache carried on a medium crossed the gap without a trace**
  (milestone-7 review, A9). `meta/fileserve/` is outside coverage (B-060)
  and produced no finding at all, so anything under it — and it stays on
  the medium after `tobby media import` — travelled unreported in both
  directions. The verification now summarizes it (`TBY-MED-023`: files and
  bytes, ignored and rebuilt) and reports as uncovered (`TBY-MED-020`)
  every entry that does not have the shape of an extraction.
- **Trust-scope partitioning holds both ways** (B-057): a key declared
  for a scope, such as an emergency key, no longer admits recipes outside
  that scope — on synchronization, plan, pre-push re-verification,
  destination media verification or the store integrity check. The
  reservation follows the key: the same public key configured again under
  a name no scope lists stays reserved.
- **One listener-wide security-header middleware** (NFR-022): nosniff,
  a same-origin referrer policy, frame denial, HSTS under TLS or `server.secureCookies`, a
  CSP on every response and `Cache-Control: no-store` on authenticated
  ones; `/api/v1`, `/v2/`, `/files/` and the probes carried none before.
- **FileSet files served from `/files/` are sandboxed** by their CSP: an
  HTML or SVG file in a FileSet could run script on the UI's origin.
- **CSRF and origin check on every cookie-authenticated change**, UI and
  API (NFR-012): refused cross-origin even with a valid token; sign-in and
  the FR-075 override refuse cross-origin changes too; a forged request
  never renews the victim's session.
- **Adversarial review of milestone 7, second pass: forgery under the
  authentication override, VEX subcomponents, OCI layout import.**
  - **`Origin: null` no longer passes the origin check** (B-069). Under the
    FR-075 override the origin check is the only protection against forged
    requests, and it treated `null` as no origin: a page served with
    `Referrer-Policy: no-referrer`, or a sandboxed frame, makes the browser
    send it on a cross-origin POST, without `Sec-Fetch-Site` over plain
    HTTP — so another site could change the instance as its anonymous
    administrator. The instance now answers `Referrer-Policy: same-origin`,
    under which browsers send the real `Origin` on its own posts, and
    refuses `null` (`TBY-AUTH-004`), with or without a session. The API
    also decoded JSON whatever the `Content-Type`, so a `text/plain` fetch
    needed no CORS preflight: a body must now be declared
    `application/json` (415 `TBY-SRV-005`). The `Host` header is not
    validated — the instance has no configured public name — so DNS
    rebinding stays possible under the override; the authentication page
    says how to deploy against it.
  - **A VEX subcomponent covered packages beyond its purl** (B-070). The
    translation kept only package names: the type and the version were
    dropped, and a namespaced purl added its bare last segment, so
    `pkg:golang/github.com/good/yaml` covered any `yaml` (Debian, PyPI…) and
    `pkg:deb/debian/openssl@3.0.11` covered openssl 1.1.1 in every later
    image of a repository-scoped product. A subcomponent now covers a
    finding only when the package URL the scanner gives it (Trivy's
    `PkgIdentifier.PURL`, now kept on every finding as `purl`) matches
    exactly: type, namespace, name, the declared version and epoch, the
    declared qualifiers. A finding without a package URL is not covered by
    any subcomponent; a subcomponent with a subpath makes its product
    unbounded.
  - **The OCI layout import escaped `hardening.disableUnitImport` and read
    as seeded content** (B-071). `POST /api/v1/oci-layout/import`,
    `/admin/oci-layout` and `tobby import` brought in content no recipe
    manages on an instance hardened against it, and recorded no provenance,
    so it showed as `seed` — not removable, counted as seed by
    `tobby_store_unmanaged_repositories`. All of them, and a queued task
    resumed after a restart, now refuse with `TBY-POL-005`, audited as
    `hardening.refused`; what lands otherwise is a `unit-import` of origin
    `oci-layout`. A media import stays open under the switch: it is the
    destination's normal path, delivering only what the medium's verified
    recipes deliver, and its content is class `recipe`.
- **Bounded inputs** (NFR-023): claimed user names are bounded before
  verification and audit, identity-provider responses to 2 MiB, OIDC
  subjects and SAML NameIDs grammar-checked; a task record whose
  identifier does not match its file name and a media manifest with
  trailing data are refused.

- **Adversarial review of milestone 7, second pass: a medium's own
  ingredient list decided what was served** (B-066, B-063 reopened). The
  ingredients of a delivery were read from the medium's bookkeeping
  (`meta/recipes.json`, copied into `meta/media.json`), which is unsigned
  by design, and never compared with the signed recipe document. Whoever
  held the medium could add an "ingredient" of their choice to a properly
  signed recipe, or change an ingredient's digest, then re-inventory: every
  hash agreed, the recipe verified, and the foreign image entered the
  served set that an open gate hands out on `/v2/` and `/files/`. The
  verification now reads the recipe document out of the artifact it has
  just re-hashed (layout, cooked profile and §11.3 name and version
  checked, every byte hashed again), and the walk, the ingredient signature
  checks and the served set follow that document's list only. A recipe
  whose bookkeeping lists an ingredient, digest, tag or location the
  document does not pin is blocked whole with the new `TBY-MED-016`, no
  override; an artifact that carries no recipe document is blocked with
  `TBY-MED-014`.
- **Adversarial review of milestone 7, second pass: the media gate
  answered before authentication** (B-067). The gate was mounted outside
  the registry's authentication, and an open gate answers `/v2/_catalog`
  and `tags/list` itself, from the verified set: an anonymous client
  listed every verified repository and tag of a guarded destination,
  although registry reads need the viewer role (ADR-0009). Authentication
  now runs first on `/v2/` and on `/files/`; a FileSet declared anonymous
  still reaches the gate without credentials. The gate's refusals no
  longer name a medium without media ID by the store's path on the host:
  they read `(no media ID)`, and the path goes to the instance log.

### Documentation

- **The documentation was checked statement by statement against the
  code**, then reviewed independently: about seventy statements corrected
  in English and French, among them how media waivers, the unsigned
  Retriever and a stale vulnerability database really behave. The
  newcomer path is rebuilt: two tutorials that state their prerequisites
  and show each expected result (a first promotion into a zone registry,
  then the same image across an air gap on one machine), a glossary, and
  a home page with a door for operators. The project site is
  `https://tobbyfetch.dev`.
- **The error reference is generated from the catalog** (`mise run
  errors-ref`): cause and action of every `TBY-*` code are the binary's
  own sentences, in both languages, with an index by domain and the
  exit-code table; every existing anchor is kept, and CI fails when a
  page drifts from the catalog.
- **Five advanced pages**, in English and French, replayed against real
  instances where the page says so: upgrade and rollback, adding a zone
  to a cascade, automating through the API and CI, the chart values with
  sizing, and rotating keys and secrets.
- The diagnostic bundle page says the archive holds personal data — the
  actors and client addresses of the audit records, the zone, host paths —
  to be handled as such; the backup and rebuild page states that POSIX ACLs
  are not read by the start check (a named entry counts as group access).
- **Theming**: the design tokens are documented as the surface of
  `ui.themeOverride`, with the accessibility contract an override takes
  over, in English and French. A test keeps the page and the stylesheet in
  step.
- **Consumption aids** page (EN/FR): the mapping table, the generated
  `registries.yaml`, and the limits of both.

- **French parity** (7.2): every English page of the documentation now has
  its French counterpart, and three pages are new in both languages: the
  security model, troubleshooting by symptom (with the `TBY-*` codes and
  their corrective actions), and the emergency path (R-21), the end-to-end
  procedure for a locally written recipe signed with the organization's
  emergency key and admitted under a declared `emergency` trust scope.
  Pages describing the stale "upcoming" state of the milestone 6 controls
  (scanning, OIDC, SAML) were brought up to date.

## [0.6.0] - 2026-11-12

Milestone 6: hardened controls and enterprise identity. Every container
image is scanned for vulnerabilities under an advisory or blocking policy,
judged by its content rather than its declared kind; people sign in through
OpenID Connect or SAML 2.0; a store can be verified on demand; content
admitted under a relaxed trust scope stays marked; a medium prints as a
transfer slip; and Tobby updates through its own channel.

### Added

- **The transfer slip** (R-07): the Media screen as a printable,
  bilingual (EN/FR) document — the medium's identity, freshness and
  inventory, the verification report, the vulnerability-scan reports per
  recipe and element with the database age and the mode (advisory or
  blocking), and the reduced-assurance markers, shown beside the recipes
  they qualify as well as in a section of their own. Exported as
  self-contained HTML (inline print rules, nothing loaded, its own
  `Content-Security-Policy`) or plain text, from the Media screen
  (`GET /media/slip`), the API (`GET /api/v1/media/slip`, `format=html|text|json`,
  `lang=en|fr`, `download=1`, role viewer) and the command line
  (`tobby media slip`, which verifies a destination medium first and
  writes nothing). It hashes nothing and runs no verification. It is
  **unsigned and says so at its head and its foot**, in every format and
  language: an aid, not proof of authenticity (ADR-0006, ADR-0016). A
  browser test opens and prints it under its policy. Documentation: *The
  transfer slip* (EN/FR).
- **Every container image is scanned at retrieval**, in passthrough as in
  mirror mode, with Trivy run as a **pinned external binary** (0.76.2),
  offline (`--offline-scan`, `--skip-db-update`, `--skip-java-db-update`
  and the other skip flags), out of process on a private copy of the
  image, with a minimal environment, a deadline (`scan.timeout`, 10m) and
  bounded outputs; its digest is verified before every execution
  (FR-031, ADR-0008).
- **A policy in three levels**: the instance (`scan.mode`, advisory by
  default, `scan.threshold` 7.0, `scan.exceptions`), the Retriever
  (`spec.scanPolicy`) and the recipe annotation
  `recipe.tobby.dev/scan-threshold`, which can only lower the threshold.
  A threshold posed by a Retriever or a recipe is blocking for its
  perimeter. A finding without CVSS sits at the lower bound of its
  severity band; `UNKNOWN` is reported, never compared; expired
  exceptions no longer apply and are reported.
- **A refusal withholds the recipe whole** (R-19 grain): not stored as a
  cookbook entry, not recorded on the medium, not pushed; the other
  recipes cross. Audited as `scan.block`. Under a blocking policy an item
  that could not be scanned is refused too.
- **Per-item reports** in the task document (`items[].scan`, the API and
  the task screen): findings, verdict, the policy and the levels that set
  it, exceptions, reasons, and the **database age in every report**.
- **The database and the scanner travel by the `tobby-system` channel**
  (FR-032, 6.2): the database as an OCIArtifact, the binary as a FileSet
  for Linux and Windows hosts, both found in the recipe graph even on a
  medium written by another instance; the container image bundles the
  pinned binary at `/usr/libexec/tobby/trivy`; macOS takes it from the
  `PATH`. A Retriever listing `tobby-system` first arms the scanner in the
  same run.
- **R-13 freshness**: `scan.maxDbAge` (168h) and `scan.maxDbAgeAction`
  (`warn`, or `block` — refused with `TBY-SCN-004`).
- **A degraded mode that is never silent**: banners (degraded, advisory,
  stale), a startup log record, the Retriever screen's scanning indicator,
  and the `tobby_scan_*` metric families.
- `TOBBY_SCAN_*` environment variables; error codes `TBY-SCN-001..008` and
  `020..022` are emitted; documentation: *Vulnerability scanning*, *The
  vulnerability database across the air gap* (EN/FR), configuration and
  metrics references; ADR-0008 amended (its example configuration follows
  the FR-031 amendment).
- **Tobby updates through its own channel** (R-25, channel half): an
  end-to-end test and the crucible scenario `m6/a-self-update` carry the
  recipe of Tobby itself — image, chart, binaries FileSet — across the air
  gap by the standard mirror flow, under a site key; a release signed by
  the project key alone is refused at the destination. Documentation:
  *Updating Tobby in an isolated zone* (EN/FR). No self-update (NFR-019).
- **Releases are recipe-ready** (R-25, publication half). Every release
  now also publishes the Linux and Windows binaries (amd64 and arm64) to
  `ghcr.io/tobby-fetch/binaries/tobby:vX.Y.Z` as a `FileSet`: one
  multi-platform image index whose children each hold the release binary,
  byte-for-byte, so a recipe pins it by digest and keeps only the
  platforms its zone runs. The index is signed keyless and carries SLSA
  provenance from the trusted container builder; each binary's CycloneDX
  SBOM is attached to its child as a signed cosign attestation. The
  existing image and chart are referenced as they are, not republished.
  `examples/tobby.yaml` carries Tobby into a zone — image, chart and
  binaries — with placeholder digests to replace from the release notes;
  that recipe is signed by the site's own chain, never by the project's
  key, and nothing updates by itself. `docs/release-verification.md`
  shows how to verify the new artifacts.
- **The release workflow can be rehearsed.** A `workflow_dispatch` run of
  `release.yml` is always a dry run: it runs every job, publishes only
  under `ghcr.io/tobby-fetch/dry-run/`, and creates no GitHub release,
  pushes nothing to the Homebrew tap and attaches no winget or Scoop
  manifest — those results are kept as workflow artifacts instead.
  `tools/check-publish-target.sh` re-checks the target name in every
  publishing job.
- **Enterprise sign-in: OpenID Connect and SAML 2.0** (6.3, FR-070,
  FR-071). `auth.oidc.*` signs in through an OpenID provider
  (authorization code flow, PKCE S256, state and nonce, discovery from
  the configured issuer only, asymmetric signatures only); `auth.saml.*`
  through a SAML identity provider, SP-initiated only, against pinned
  metadata and a pinned signing certificate, with an anti-replay cache
  and a configurable clock tolerance (`auth.saml.clockSkew`, at most 5m).
  Groups map onto the three roles in configuration; a person in no mapped
  group is refused (TBY-AUTH-017), never given a default role. The
  round trips live under `/auth/`; the SP descriptor is served at
  `/auth/saml/metadata`. Both methods are off by default and coexist with
  local accounts and tokens on the same sign-in page.
- **Continuity when the identity provider is down** (R-20, FR-078). An
  unreachable provider never stops the instance from starting nor ends a
  session: the sign-in page states it with TBY-AUTH-016 naming the
  provider and keeps the local form, tokens keep working, and federated
  sign-in comes back without a restart. Every local sign-in while a
  federated method is enabled is audited as
  `auth.local_under_federation`.
- **Idle session expiry and optional token expiry** (R-14, FR-072
  amendment). UI sessions end after `auth.session.idleTimeout` (default
  30m) without user activity, on top of `auth.sessionTTL`: the page's own
  background polls do not count, so a tab left open still expires, and
  the sign-in page explains it with TBY-AUTH-005 and returns to the page.
  Tokens take an optional expiry at creation (lifetime in days on the
  screen, `expires` in the API), and `auth.tokens.defaultLifetime` gives
  one to tokens created without; an
  expired token is refused with TBY-AUTH-013. New audit events
  `session.expire` and `token.expire`; a revoked token's refusal is now
  recorded under its name.
- **Authentication metrics** `tobby_auth_attempts_total`,
  `tobby_auth_sessions_expired_total`, `tobby_auth_idp_reachable` and
  `tobby_auth_local_logins_under_federation_total`.
- **A reduced-assurance marker on content admitted under a relaxed trust
  scope** (R-22, FR-037). A recipe admitted unsigned by a declared scope,
  and every item it reaches, carries the marker (`level: reduced`, the scope,
  the reason) in the task report and the API, the recipes, task and media
  screens, an `assurance` log field (with `assurance_scope`) present only on
  such records, the `tobby_assurance_reduced_recipes` metric by scope, and
  its entry in the media manifest. The destination re-reads the manifest's
  marker and shows it as a claim of the source zone, beside the marker its
  own trust verdict gives — a manifest claiming nothing never hides it.
  Nothing is written into the destination registry: transferred content
  stays bit-exact.
- **On-demand store verification** (R-31, FR-057). `tobby store verify`
  verifies a whole store, in either mode — an instance's store and a
  transportable one are verified the same way: every blob is re-hashed
  against the digest it is stored under; every manifest reachable from a
  recorded recipe is complete (a platform-filtered index stays complete);
  every recorded recipe signature verifies against the trust roots
  configured now, scopes applied; content that no recipe and no protected
  root reaches is listed as orphaned. The same verification runs from the
  new Store integrity screen (`/integrity`) and `POST /api/v1/store/verify`,
  as a tracked task, one at a time (`TBY-INT-004`); `GET
  /api/v1/store/verification` serves the last report. The report is
  timestamped, carries the run identifier, and names every defect as a
  taxonomy code (`TBY-INT-001`, `-002`, `-005`, `TBY-SIG-001`) with the file
  or object concerned; orphans (`TBY-INT-003`) are notes that never make
  the verdict "defects". It only reads: it repairs and deletes nothing and
  leaves the store byte-identical. `--output json` carries the report, with
  its schema published beside the others; exit 0 for an intact store, 4 for
  a defect. Metrics `tobby_integrity_verifications_total` and
  `tobby_integrity_last_verification_timestamp_seconds`, and a `store.verify`
  audit event. The
  verification runs on a lane of its own, so a synchronization never waits
  behind it, holds the content lock in read, and is cancellable
  (`POST /api/v1/store/verify/cancel`, `TBY-INT-006`). `tobby store verify
  --instance <url> [--wait]` drives a running instance; without it, the
  command refuses a store an instance is serving. No recurring schedule: v1
  verifies on demand.

### Changed

- **Upgrading from v0.5.x: nothing to change to keep an instance running,
  but one default is new — vulnerability scanning now runs, in advisory
  mode.** Every container image retrieved is scanned (there is no "enabled"
  switch), and with `scan.mode` left at `warn` the findings are reported —
  in the task report, the API, the interface and the metrics, with the
  database age — and **nothing is withheld**. An instance with no scanner
  or no database shows the degraded-mode banner instead. To refuse what
  violates a threshold, set `scan.mode: block` (or `TOBBY_SCAN_MODE=block`;
  `scan.threshold`, 7.0 by default, is the CVSS score from which a finding
  violates the policy), or pose a threshold for one perimeter: a Retriever's
  `spec.scanPolicy.threshold` or a recipe's
  `recipe.tobby.dev/scan-threshold` annotation, either of which is blocking
  for what it covers. A refusal withholds the whole recipe. See
  [Vulnerability scanning](website/src/content/docs/docs/security/vulnerability-scanning.md).
  Federated sign-in changes nothing unless you enable it — every new key
  is off or defaulted. When you do, the
  callback URLs registered at the provider must be the `/auth/` paths
  (`auth.oidc.redirectURL` ending in `/auth/oidc/callback`,
  `auth.saml.acsURL` in `/auth/saml/acs`; the SP descriptor is at
  `/auth/saml/metadata`); `auth.saml.idpMetadataURL` requires
  `auth.saml.idpCertificateFile`; `displayName`, `nameClaim` and
  `nameAttribute` label the button and the person, display only. A
  federated identity is keyed on the OIDC `sub` or the SAML `NameID`, and
  audit records carry its readable name as the additive `actor_name`
  field. See [Enterprise identity](website/src/content/docs/docs/security/enterprise-identity.md).
- **A signature refusal names the trust scope that refused it.**
  `TBY-SIG-001` gains an additive `scope` parameter (empty under the strict
  default): a recipe signed by a key that is a valid trust root, but not
  one the scope matching its repository lists, is refused with the scope
  named in the message and the corrective action, in both languages — on
  synchronization, on the pre-push re-verification, in a plan and in
  destination-side media verification.
- **`/files/` authenticates through the same audited check** as `/v2/`
  and `/api/v1`: failed and expired credentials there are now audit
  records too.
- **A local password change no longer closes federated sessions** that
  happen to carry the same name; the account screen of a federated
  identity offers no password form (TBY-AUTH-010 on the API mirror).

### Fixed

- **No chart pushed by `helm push` could be synchronized** (B-056). The
  top-level `mediaType` of an OCI manifest is optional and helm omits it,
  so a `HelmChart` ingredient published with helm failed in `TBY-SRV-001`
  (`unsupported manifest media type`) at synchronization, and in
  `TBY-STO-002` on a one-off import. Tobby now falls back to the type the
  registry served, then to the OCI image manifest type; the stored manifest
  stays bit-exact.
- **A recipe admitted by an `allowUnsigned` scope was refused at push
  when its cookbook host carries a port** (B-055). Trust scopes match the
  canonical nominal repository (`registry_5000/cookbook/...`, ADR-0013),
  and the synchronization and `tobby media verify` decided in that form;
  the re-verification before every push (FR-033) decided on the raw
  `registry:5000/...` spelling, matched no scope, and refused the recipe
  in `TBY-SIG-001` with an empty scope — on a passthrough cycle right
  after the synchronization admitted it, and on `tobby media import` right
  after the verification report called it pushable. The push now takes
  its trust decision in the same canonical form. Hosts without a port,
  Docker Hub included, were not affected.
- **A Tobby serving as a zone registry refused a sparse index** (B-036).
  A recipe that keeps only some platforms of a multi-platform ingredient
  transfers the original index at its pinned digest, listing children it
  does not carry (FR-022). Tobby's own store has always held such an
  index, but its `/v2/` endpoint kept the registry library's default and
  refused a pushed index whose members were not all present: the
  promotion of a connected instance survived it only by fetching the
  missing platforms, and a media import into an isolated zone — which
  cannot — failed, images and FileSets alike. The embedded registry now
  accepts partial platform sets, as FR-042 requires; every other manifest
  check is unchanged. `examples/tobby.yaml` and *Updating Tobby in an
  isolated zone* no longer ask for every platform of the binaries
  FileSet, except for a third-party zone registry that refuses sparse
  indexes.
- **A tab left open on a task page could expire without saying so**
  (B-038). Its two pollers race: the first to find the session dead
  clears the cookie, the second then presents none and redirected to a
  plain sign-in page, which the browser followed last — TBY-AUTH-005 was
  lost. A background poll without a cookie now carries the expiry marker
  too. The Store integrity screen's poll gains the background marker, so
  it no longer renews the session, and the template check covers every
  page.
- **A store verification no longer stalls content writes** (B-041). It
  held the shared side of the content lock for its whole walk; a removal
  asked for meanwhile queued on the exclusive side, and Go's
  writer-preferring lock then blocked every later write — a passthrough
  promotion, a synchronization — until the walk ended. The verification
  now holds a lock of its own that only removals wait on.
- **`tobby store verify` and the media commands no longer delete upload
  sessions** (B-042). Every store opening started the registry library's
  upload purger, which removes upload sessions older than a week after a
  random delay of up to an hour: a verification promised to be
  byte-identical could delete files from the store or the medium. Those
  commands now open the store for inspection, without the purger; `tobby
  serve` keeps it.
- **A sparse index no longer keeps someone else's blob alive** (B-043).
  Since the embedded registry accepts partial indexes (B-036), any client
  could push an index naming, as a child, the digest of a blob it never
  uploaded — a layer of another repository. The garbage collector marked
  every child digest, held or not, so that blob survived the removal of
  its repository and was no longer reported as orphaned by the store
  verification. Only children the repository actually holds are marked
  now.
- **The store verification sees a lost platform** (R-31, B-044). An
  absent child of an index was always read as a platform the recipe had
  not selected (FR-022), so a platform lost from the store passed as
  complete. The recipe graph now records, per index ingredient, the
  children the recipe retained, and the verification reports a retained
  child that is missing (`TBY-INT-002`). Records written before v0.6.0
  carry no such list and are read as before until resynchronized.

### Security

- **Go 1.27.4** (from 1.27.3), which fixes GO-2026-6859 in `net/http`:
  the `go` directive, the pinned development toolchain and therefore the
  release binaries and the apk, built from Wolfi's `go-1.27` line with the
  exact patch release forced from `go.mod`.
- **The release CVE gate now sees the Go binaries** (B-037). Trivy's
  image scan reads the apk database and does not look inside the files a
  package installed, so the dependencies of Tobby and of the Trivy it
  embeds went unscanned. The `image-scan` job of the release, and the
  weekly rebuild, now extract `/usr/bin/tobby` and
  `/usr/libexec/tobby/trivy` from the image for both architectures and
  scan them as a root filesystem, at the same CRITICAL/HIGH threshold.
- **A release rehearsal can no longer publish under the real names**
  (B-039). The `version` input of a `workflow_dispatch` run was checked
  line by line, so a multi-line value passed and its extra lines
  (`dry_run=false`, `image=…`, a heredoc) reached the job outputs, which
  the publishing jobs trusted through `dry_run != 'true'`. The decision now
  lives in `tools/release-meta.sh`: any control character refuses the run,
  only the push of a `v*` tag is a release, every publishing step tests
  `dry_run == 'false'` **and** the tag-push event, and
  `tools/check-publish-target.sh` refuses a real name outside a tag push.
  `tools/release-meta-test.sh` locks it in CI.
- **Only the signed tobby-system recipe arms the scanner** (B-040). The
  scanner binary and the vulnerability database were taken from any
  recipe record whose ingredient repository *ended* like the upstream
  one: a third-party recipe admitted under a relaxed trust scope could
  name `evil.example/ghcr.io/aquasecurity/trivy` and have its binary
  executed as the pinned one, or ship an empty database that passes
  everything. Only the recipe named `tobby-system`, admitted with its
  signature verified, now delivers, and the repository is compared whole
  under the base prefix its own record states.
- **A channel-delivered scanner binary is re-hashed before it is reused**
  (B-045). When the delivery had not changed, the copy already unpacked
  was run by the version probe of the next refresh without being hashed
  again, so a file swapped in the work directory executed once. It is now
  re-hashed before reuse — and unpacked again when it differs — and every
  origin's binary is verified right before the version probe.
- **A scanner binary repaired on disk is reported.** When a refresh finds
  the unpacked channel binary changed since it was verified — after a
  refused scan, after a run that records tobby-system, or at startup — it
  still unpacks the verified delivery over it without running it, and now
  also logs a WARN record with the path, the expected digest and the one
  found, and writes a `scan.scanner.repaired` audit event (outcome
  `failure` when the delivery cannot be unpacked again). An intact unpack
  is not reported.
- **The scanner's work directory is private** (B-046). Without a state
  directory it was the fixed `os.TempDir()/tobby-scanner`, which another
  local user could create first and fill with a database the scanner then
  reused unverified. It is now a fresh 0700 directory removed at shutdown,
  and any work directory that is a symbolic link, belongs to another user
  or is writable by others is refused (degraded mode, `TBY-SCN-001`).
- **Index children without a platform are scanned** (B-047). The scan of
  a multi-platform image skipped every child without a platform or in
  `unknown`, while those children were copied and pushed: content crossed
  unexamined, even under a blocking policy. Only a genuine attestation
  manifest is skipped now; any other child is scanned, and one the
  scanner cannot read is refused under `block`.
- **A database dated in the future is never fresh** (B-048). Its age was
  clamped to zero, so a build timestamp ahead of the clock — a wrong host
  clock, or forged metadata — read as a database built just now, for ever.
  Beyond one hour of tolerated skew it is now stale, with a code of its
  own (`TBY-SCN-008`), on the report, the banner, the indicator and the
  metric, and refused under `scan.maxDbAgeAction: block`.
- **A flood of sign-in starts no longer evicts other people's sign-ins**
  (B-049). Each unauthenticated `GET /auth/oidc/login` or
  `/auth/saml/login` adds an entry to a table bounded at 4096 that evicted
  its oldest entry: 4096 requests pushed out every federated sign-in in
  flight. Starts are now rate-limited per network origin (burst 30, then
  one every 2 s, refused with the new `TBY-AUTH-018`, HTTP 429), one
  origin holds at most 32 entries, and a full table evicts from the origin
  holding the most.
- **A local account or token can no longer be named like a federated
  identity** (B-050). `oidc:<sub>` and `saml:<NameID>` key federated
  identities, but an account or token could be created as `oidc:…`, and
  the audit trail then showed two principals under one name. `:` is now
  refused in local account and token names, from the CLI, the interface
  and the API, with the new `TBY-AUTH-019`.
- **A `NaN` scan threshold is refused** (B-051). The range check of
  `scan.threshold` was written as `< 0 || > 10`, which `NaN` passes, and
  `TOBBY_SCAN_THRESHOLD=NaN` parsed: a threshold no comparison can be
  true against. `NaN`, the infinities and anything outside `[0, 10]` are
  now refused in the file and the environment, and a recipe annotation
  of that kind applies as `0` and is reported, like any unparsable one.
- **The CLI no longer sends its API token in clear across the network**
  (B-052). `tobby sync` and `tobby store verify` with `--instance
  http://…` sent `Authorization: Bearer` to any host. A token now goes
  over `http://` only to this host (loopback); another host needs
  `https://`, or the explicit `--allow-plaintext-token`, which warns on
  every run (FR-075). Any other scheme is refused.
- **The govulncheck gate no longer lets an allow-listed module hide
  another** (B-053). Findings were indexed by advisory alone, so an
  advisory reached in two modules kept only the last finding read: when
  that was the allow-listed module, the other one passed. They are now
  indexed by advisory and module.
- **What a withheld recipe leaves in the store is stated.** Its
  ingredients are fetched before they are scanned, so their bytes stay in
  the store and travel on a medium, delivered by nothing. The refusal's
  log line now says so, `tobby store verify` reports that content as
  reachable from no recipe (locked by a test), and *Vulnerability
  scanning* and *Managing media* (EN/FR) document it.
- **A declared kind no longer bypasses vulnerability scanning** (B-054,
  ADR-0017). Only ingredients declared `ContainerImage` were scanned: an
  image declared `OCIArtifact` (an "LLM model"), or a `docker save`
  archive carried as a file of a `FileSet`, crossed unexamined, under a
  blocking policy too. Every other ingredient is now inspected by its
  content — image config, filesystem layers that really are tars,
  `docker save` archives and OCI layout tars recognized by their bytes,
  one level deep, streamed and bounded, without extraction — and scanned
  when it is or carries an image, under the same policy. The report says
  so (`TBY-SCN-023`, with a `content` object); an ingredient holding no
  image gets an `out-of-scope` verdict (`TBY-SCN-024`); content that
  cannot be judged is refused under a blocking policy. The signed
  `tobby-system` recipe's own deliveries are evaluated advisory
  (`TBY-SCN-025`), so a zone can always arm its scanner.

## [0.5.2] - 2026-11-09

The reference Helm chart is now published with every release, as a signed
OCI artifact, and it deploys the release it ships with again.

### Fixed

- **The reference chart deployed v0.3.0** (B-035). Its default image tag
  is `v` + `appVersion`, and `appVersion` had stayed at `0.3.0` since the
  milestone-3 release: a default `helm install` of a v0.4.x, v0.5.0 or
  v0.5.1 checkout ran the v0.3.0 image — without passthrough hardening,
  without mirror and air-gap, without B-033/B-034. The only thing meant
  to move it was a sentence in a comment. `tools/check-chart-version.sh`
  now fails CI when the chart's `version`/`appVersion` lag the newest
  release in this changelog or when the install docs pin another
  version, and fails the release when they differ from the tag. If you
  installed with `--set image.tag=…`, you were not affected.

### Added

- **The chart is published to `oci://ghcr.io/tobby-fetch/charts/tobby`**
  by the release workflow, after the image passed its CVE gate, and
  signed with cosign keyless like the image. The release notes carry its
  digest and the verification command. The chart's `version` now equals
  the Tobby version: chart `0.5.2` deploys image `v0.5.2`.

### Changed

- **The install documentation installs from the OCI chart**, with
  `--version` pinned, rather than from a repository checkout
  (`deploy/README.md`, the Kubernetes deployment and upgrade pages, EN
  and FR). The upgrade instructions warn that `--reuse-values` keeps an
  `image.tag` set by an earlier upgrade.

## [0.5.1] - 2026-11-07

Maintenance release: the toolchain, every Go dependency and every pinned
tool move to their latest releases. The new static-analysis rules that
came with them found two real defects in the web UI's request handling,
fixed here.

### Security

- **The post-login redirect could leave the host** (B-033). The `next`
  target of `/login` (and the `back` target of the language and theme
  switches) was refused only when it started with `//`. A browser also
  reads a backslash as a slash and strips tab, CR and LF before
  resolving a `Location` header, so `/\evil.example` or
  `/<TAB>/evil.example` sent a user who had just signed in to another
  host — the classic phishing relay. Any backslash or control character
  now sends the user to the dashboard. Locked by a unit test over the
  browser-equivalent spellings and by an end-to-end sign-in, both played
  against the original code first.
- **UI request bodies were unbounded** (B-034). The session gate's
  anti-forgery check and the sign-in form read their fields with
  `PostFormValue`, which also accepts `multipart/form-data` and spills
  file parts above 32 MiB to temporary files without limit — on
  `/login`, before any authentication. Every UI route now reads at most
  16 MiB, which leaves the largest legitimate submission (a 4 MiB recipe
  document, a certificate/key pair) untouched. Locked by a test that
  streams 64 MiB at `/login` and `/lang`, failing on the original code.
- The language and theme preference cookies are now `HttpOnly`, like
  the session cookie; no script of the UI reads them.

### Changed

- **Go 1.27.3** (from 1.25.13): the `go` directive, the release
  binaries, and the Wolfi `go-1.27` line the apk is built with.
- **Every Go dependency at its latest release**, among them
  `distribution/v3` 3.1.2, `go-containerregistry` 0.22.1,
  `klauspost/compress` 1.20.3, `prometheus/client_golang` 1.25.0,
  `logrus` 1.10.2, `go-i18n` 2.7.0, `golang.org/x/{crypto,net,sys,term,text}`,
  the OpenTelemetry 1.47 line pulled in by `distribution`, and the
  `recipe-spec` SDK. The browser suite (R-38) is ported to chromedp
  0.23, whose API is now generic; every scenario keeps its assertions.
- **Pinned tools**: golangci-lint 2.15.0, govulncheck 1.9.0, melange
  0.64.0, apko 1.4.17, nfpm 2.48.0, cyclonedx-gomod 1.12.0, crane 0.22.1,
  helm 4.3.1 and oras 1.3.6 (checksums re-pinned); GitHub Actions
  re-pinned to their latest releases by commit digest, among them
  `withastro/action` v6 and `actions/deploy-pages` v5.
- **Website**: Node 26 LTS, pnpm 12 (the install-script allowlist moves
  to `pnpm-workspace.yaml`, the `pnpm` field of `package.json` being no
  longer read), Astro 7.4 and Starlight 0.42.
- **Crucible** system containers run Alpine 3.24.

### Fixed

- **The weekly image rebuild had been failing since melange 0.58**,
  which requires Go ≥ 1.26.2 while the workflow builds its tools with the
  toolchain of the release it rebuilds. The Go 1.27 move unblocks it.

- **Source substitution examples doubled the origin host.** The
  configuration reference and the cascade page showed
  `docker.io: registry.upstream.example/docker.io`. A substitution
  appends the full canonical path, origin host included, so that value
  fetched `…/docker.io/docker.io/library/nginx`. The value is a host,
  plus at most the upstream's base path. The cascade page now says what
  the substitute registry must hold, upstream Tobby and pull-through
  proxy alike. A Harbor proxy-cache project, or an Artifactory or Nexus
  remote, is named after the canonical origin host. The page gives
  worked names for the common public registries and for a host with a
  custom port.

## [0.5.0] - 2026-08-27

### Added

- **Mirror mode is a complete operating mode** (feature 5.1, FR-014,
  FR-050, FR-054). A synchronization is triggered by hand — never by a
  loop, and mirror mode builds no scheduler at all rather than leaving one
  idle — and what it leaves behind is a self-contained store that is the
  unit of transport: artifacts, recipes, operation logs, and the media
  manifest that describes them.
- **The media manifest** (FR-054). Every mirror synchronization ends by
  writing `meta/media.json` into the store, after any prune, so the
  inventory describes what the medium finally holds: the store and
  manifest format versions, a media identifier, the zone the medium is
  addressed to, the producing version and run, the Retriever resolution
  timestamp, the fulfilled recipes with their pinned ingredients, and a
  file-by-file inventory of paths, sizes and digests.

  It is **unsigned, and nothing rests on it** — Tobby holds no private key
  and could not sign one. Authenticity comes from the recipes' cosign
  signatures verified against the *destination's* trust roots, and from
  every ingredient matching its pinned digest; trust material found on the
  medium is ignored. Verification therefore checks each covered file
  against its inventory entry **and** against its own content address: an
  attacker who corrupts a blob and rewrites the inventory to agree defeats
  the first check and is caught by the second. Without that, an unsigned
  manifest would be load-bearing, which is the one thing it must never be.
  Recorded in `ADR-0016`.
- **Blocking at the right granularity** (FR-054 amendment R-19). FR-054
  read as a verdict on the whole medium while RECIPE-SPEC §12.3 required
  failing closed per item, and the two are now the same sentence. The unit
  is the **recipe**: one whose signature verifies and whose every reachable
  object matches its pinned digest is pushable; one that fails either is
  blocked whole, with no override, and named in the report with the file
  that failed. A delivery that verified in part is not a delivery — but
  withholding what failed is not the same as discarding what did not, so a
  damaged medium still hands over its intact recipes. Four conditions stay
  medium-wide, because per-recipe salvage means nothing for them: an
  unusable manifest and an altered recipe graph, neither overridable; a
  foreign zone and a stale medium, both overridable by an administrator and
  audit-logged. RECIPE-SPEC §12.3 was amended to say this normatively,
  since "the affected item" left two conforming implementations free to
  behave in opposite ways on the same damaged medium.
- **Media identity and freshness** (FR-052/FR-054 amendments, R-28). A
  media identifier is minted with the store and stays stable across
  re-synchronizations onto it, appearing in the manifest and in the logs on
  both sides so an incident traces back to a physical object. The
  destination remembers, per zone, the identifier and resolution timestamp
  of the last medium it imported — in its **state** directory, never on the
  medium — and refuses an older one by default, naming both timestamps.
  These are anti-accident guards, not security controls: the manifest is
  unsigned, so a hostile party can forge a timestamp. What they prevent is
  an operator re-importing last month's disk and rolling a zone backwards.
- **Pre-flight: does it fit, and will it go through** (feature 5.2,
  FR-055). Before a synchronization or an export, the bytes to transfer are
  computed per recipe and in total — deduplicated by digest, net of what
  the target already holds — against the target's free space and its
  filesystem's per-file ceiling. A projection above free space minus a
  configurable safety margin (default 10 %) is refused before any transfer,
  stating the shortfall in bytes (`TBY-STO-004`); a filesystem positively
  identified as unable to hold the largest file to be written is refused
  naming the limit (`TBY-STO-005`), single-tar exports included; an
  unidentifiable filesystem warns rather than refuses. The file-size
  ceiling is judged **before** free space, because a FAT32 volume with
  terabytes free still cannot hold the blob and "not enough space" would
  send an operator to buy a disk that fixes nothing. Detection is
  deliberately honest per platform — `statfs` magic on Linux,
  `f_fstypename` on macOS, `GetVolumeInformationW` on Windows — and a
  filesystem this build knows no ceiling for is reported as unidentified,
  never as capable.
- **Plan mode: simulate before acting** (FR-055 amendment R-04). A
  side-effect-free operation in both modes, from `tobby sync --dry-run`,
  `POST /api/v1/plan` and the screen, over the configured Retriever or a
  candidate document: resolved versions, per-digest statuses, deduplicated
  volumes, projected prune, and the policy verdicts reachable without a
  transfer. It writes nothing, pushes nothing, and does not advance a
  passthrough instance's refresh schedule — a plan that moved the cadence
  would turn a diagnostic into a side effect. Exit codes distinguish
  nothing to do, changes planned, and refused by policy, so it works as a
  CI gate.
- **Prune to the Retriever** (FR-045, and R-33 for passthrough). Content a
  recipe brought and the resolved Retriever no longer references is
  removed: on by default in mirror mode, where the operator sees the list
  and the total size before confirming, and opt-in in passthrough, where
  nobody is watching the loop and a transit store is nobody's delivery
  unit. Eligibility is a **positive** test — only recipe-provenance content
  ever goes — which protects unit imports, seeded content and the offline
  vulnerability database by construction rather than by a namespace list
  that would have to be kept in step. A configurable store-occupancy
  threshold raises a persistent banner and a metric, in both directions.
- **Secrets never travel** (NFR-020, R-16). A configured secret path that
  resolves under the store root makes the instance refuse to start, naming
  the path — the store is handed to a courier and plugged into a machine in
  another zone, so anything under it is assumed to be read by someone else.
  Resolution follows the real filesystem, so a relative path, a `..`, a
  symlink or a differently-cased spelling cannot slip past it. Secret files
  are created owner-only: mode 0600 on Unix, a protected access list
  granting the owning account alone on Windows.
- **`tobby fileset pack`** (FR-048, R-41). A local directory becomes a
  FileSet OCI image, imported through the unit-import path and servable
  under `/files/` — with no HTTP write surface anywhere in the flow, which
  is the whole point: the operator who needs to serve a handful of files
  gets them served without an upload endpoint being reopened. Packing
  refuses first what §14.5 refuses at extraction, where the operator can
  still fix the tree. The layer tar is uncompressed so that the digest is a
  pure function of the directory: a compressor's output is a function of
  its version, and a gzip layer would produce new content from an unchanged
  tree at the next toolchain bump. From the screen and the API, packing is
  confined to the directories `files.packRoots` lists, and no entry means
  no path — reading an arbitrary host directory on a network request is a
  capability an instance is given, not one it holds.

- **Windows is a validated platform, not a compiled one** (NFR-018,
  feature 5.6). `windows-latest` joins the CI test matrix and runs the
  whole suite under the race detector, twice — until now Windows was
  covered by cross-compilation alone, which checks that the code parses.
  The UC2 journey is played end to end there: a mirror synchronization
  produces a store, the store is carried to a path it has never occupied
  (the transport, simulated by a directory copy — the real removable
  device is the crucible's job), and a destination-side instance verifies
  it and pushes its content with digests identical from one end to the
  other. The runner also attaches a genuine FAT32 volume, so the FR-055
  file-size pre-flight is exercised against the filesystem it exists for
  rather than against a fixture, and the NFR-020 owner-only access list is
  read back from the objects it was applied to. Two source files written
  for Windows had been merged and released without ever executing; they
  execute now. The supported feature matrix per operating system is
  documented in *Reference → Supported platforms*, in English and French.
- **winget and Scoop manifests for the Windows workstation**
  (`packaging/winget/`, `packaging/scoop/`). Both describe the portable
  release binary pinned by SHA-256, and the release workflow renders them
  from this run's own `SHA256SUMS` and attaches them to the release.
  Neither is published automatically: submitting to `microsoft/winget-pkgs`
  is a reviewed human step, and the Scoop bucket repository does not exist
  yet. The jobs say so, precisely, with the remaining manual steps.

- **Operation on the isolated side of a physical transfer** (FR-052,
  feature 5.4). The same application, pointed at the transported store,
  now completes the journey the medium was prepared for: re-verification,
  then a differential push into the zone registry, then the signed recipes
  into the zone's own cookbook. The medium is untrusted until proven
  otherwise, and the ORDER is the guarantee rather than a sequence of
  steps — FR-054 makes verification precede any push, any serving and any
  local write, and a test watches the destination registry so that a
  single request arriving before the verification report fails the build.
  `tobby media verify` reports without touching the store; `tobby media
  import` does the whole journey; `GET /api/v1/media`, `POST
  /api/v1/media/verify` and `POST /api/v1/media/import` are their strict
  mirrors (FR-061). Exit codes follow the taxonomy classes: a zone
  refusal is a policy refusal (3), a corrupted blob a verification
  failure (4).
- Only what verification cleared is pushed, recipe by recipe (R-19,
  RECIPE-SPEC §12.3): a medium carrying two deliveries where one arrived
  damaged still delivers the intact one, and names the other with the file
  that decided it. Signatures travel with their content in **both** cosign
  layouts across this hop too (§12.2, B-015) — the classic attached tag
  and the Sigstore bundle's referring artifact with its fallback index —
  so what verified on the source zone verifies again at the destination.
  Trust roots present on the medium are ignored: a key file planted on a
  medium buys nothing, and a test plants one to prove it.
- **The operation log on the transport medium** (FR-053, FR-056). Both
  sides of a transfer now record what they did with the medium, in the
  same JSON schema as every other Tobby log, inside the medium itself —
  under `_tobby/logs/`, outside the media manifest's coverage, because a
  log written inside coverage would invalidate the very inventory it
  accompanies. Size-based rotation bounds it; an explicit `fsync` at every
  task boundary means a yanked medium loses at most the entries of the
  task in progress. Tested by execution: a process killed outright
  immediately after a task leaves that task's records readable on the
  medium. Configurable through `logging.media.*`.
- **The per-zone freshness record** advances on completed imports only
  (R-28): re-importing last month's medium is refused by default, naming
  both timestamps, and an administrator may waive that refusal
  deliberately — audited (FR-094), with the register never rolling
  backwards. The record lives in the instance state directory and never on
  the medium, since a register carried on the medium would be rewritten by
  whoever holds it.
- `zone:` (`TOBBY_ZONE`) states a destination-side instance's zone
  identity. A source-side instance reads it from the Retriever it
  resolves; an instance whose content arrives on a medium has no Retriever
  and cannot otherwise tell whether a medium is addressed to it.

- **The documentation travels inside the binary** (R-05, NFR-003 amendment
  2026-08-11). The destination zone is cut off from the network by
  definition, so documentation that lives on a website is documentation the
  operator who needs it most cannot read. `/help` now serves the whole
  corpus offline: the operations guides of both modes, the *Try* walkthrough,
  the security, recipe, project and reference sections — 50 pages, English
  and French, screenshots and diagrams included — plus the troubleshooting
  index still generated live from the error catalog, so `/help#<code>`
  anchors keep resolving against the codes this binary actually carries.
  Screens carry a contextual pointer into the guide that covers them; the
  dashboard points at the guide of the mode the instance runs.
- The embedded corpus is a byte-for-byte copy of `website/src/content/docs`
  written by `tools/helpsync`, not a second edition of it: `mise run
  help-check` (and a CI job on every documentation change) fails the moment
  the two drift apart. A link check over the corpus as embedded proves no
  cross-page link, anchor, screenshot or error-code reference points at
  nothing, in either language.
- French translations of the whole *Connected zones (passthrough)* section
  (7 pages), on the website and in the binary alike.

- Pre-flight checks before a mirror synchronization (public feature 5.2,
  FR-055). Tobby now computes, per recipe and in total, the bytes it would
  transfer — from the source manifests, deduplicated by digest, net of what
  the local store already holds — the projected store size, and the target's
  free space. A synchronization is REFUSED before any transfer when the
  projection exceeds free space minus a configurable safety margin
  (`preflight.safetyMarginPercent`, default 10 %), stating the shortfall in
  bytes (`TBY-STO-004`); it is refused when the target's filesystem is
  positively identified as unable to hold the largest file to be written —
  FAT32's 4 GiB ceiling, single-tar export archives included
  (`TBY-STO-005`) — and it WARNS, without refusing, when the filesystem
  cannot be identified. A "file too large" error arriving mid-write fails
  cleanly and leaves the store byte-identical.

  Filesystem identification is deliberately honest and per-platform:
  `statfs(2)` magic numbers on Linux, `f_fstypename` on macOS,
  `GetVolumeInformationW` on Windows. A filesystem this build knows no
  ceiling for is reported as unidentified — never as capable.

  `preflight.disabled: true` turns the gate into a report, in the FR-075
  shape: explicit, announced at startup, and logged again every time it
  lets a refusal through. The verdict keeps its refusal code, so a disabled
  gate can never be mistaken for a passed one.

- Plan mode: simulate a synchronization before running it (R-04, FR-055
  amendment). `tobby sync --dry-run`, `POST /api/v1/plan` and the
  `/recipes/plan` screen produce the same report over either the configured
  Retriever or a candidate one (a file, a URL, an OCI reference, or a
  document submitted inline): resolved versions (FR-021), per-digest
  statuses against the store and against the destination (FR-026),
  deduplicated volumes and the space verdict (FR-055), the projected prune
  (FR-045), and the policy verdicts that need no transfer — the registry
  allow-list (FR-030) and the recipes' own signatures (FR-033).

  A plan writes nothing to the store, pushes nothing, and does not touch
  the passthrough refresh schedule (FR-013). The guarantee is structural —
  the planner holds a read-only store interface and no scheduler — and it
  is locked by a test that fingerprints the entire store tree before and
  after a plan and fails on any difference.

  Exit codes make it usable as a CI gate (FR-066): `0` nothing to do,
  `5` changes planned, `3` refused by policy, `4` verification failed,
  `1` the plan could not complete. `--output json` emits the report itself,
  schema documented alongside the OpenAPI document.

- **OCI image layout export and import (FR-051).** The store — or a
  selection of recipes and repositories — can be written as a standard
  OCI image layout, directory or single uncompressed tar, readable by
  `skopeo`, `oras` and `crane`, and imported back at identical digests.
  This is the product's exit ramp, on purpose: the content is recoverable
  without Tobby. The original index of a multi-platform image travels
  unchanged, sparse platform sets included (FR-042, RECIPE-SPEC §7.1), so
  its pinned digest survives; the cosign signature artifacts of both
  published layouts — the attached `sha256-<hex>.sig` tag and the
  referrers fallback index with the referring artifact it names by digest
  — travel with the content they attest (RECIPE-SPEC §12.2). Available as
  `tobby export` / `tobby import`, at `POST /api/v1/oci-layout/…`, and on
  the `/admin/oci-layout` screen.
- **Export pre-flight numbers (FR-055 groundwork).** The export plan is a
  side-effect-free operation — `tobby export --dry-run`, `POST
  /api/v1/oci-layout/plan`, the screen's estimate — reporting the
  projected total and the size of the largest single file the export
  writes. The second number is what a target filesystem's per-file limit
  (FAT32's 4 GiB) is compared with, and a single-tar export is one file.
- **Store reset (FR-046).** A full reset behind an explicit typed
  confirmation, restricted to the admin role and audited (FR-094) —
  including on an instance running with the FR-075 authentication
  override, where the entry records the unauthenticated context. Content
  and its ledgers go; the operation history and task logs stay, because a
  trail a destructive action erases is not a trail.

- **The Media screen** (FR-062 amendment R-02), on both sides of a
  physical transfer. On the source it is the packing list read before the
  disk is unmounted: which zone the medium is addressed to, when it was
  resolved, what it delivers, what it weighs. On the destination it is the
  guided sequence FR-054 already made normative — Verify, Report, Push —
  with the Push control absent from the document, not merely disabled,
  until a verdict has cleared a delivery. Verification runs in the
  background with live progress, because a full medium is minutes of I/O
  and a frozen page is not a progress display. The report names the three
  stages separately (manifest completeness and checksums, ingredient
  digests, recipe signatures) and, for every blocked delivery, the file
  that failed. A zone mismatch and a stale medium are stated in words with
  the course of action and the administrator waiver that takes it; an
  integrity or signature verdict has none, and the screen says so. The
  screen introduces no engine behaviour: every route mirrors one under
  `/api/v1/media`, and `GET /api/v1/media/verification` serves a machine
  the state the screen polls.

- **A command line under a stable contract (R-08, FR-066 amendment).** An
  automation can depend on this CLI across versions, and four promises say
  what that means. `--output json` on every command that reports anything,
  spelled the same way everywhere — three milestone-5 lots had each
  written their own `--output` or `--json` — with the machine document
  ALONE on standard output and every log, prompt, progress line and audit
  record on standard error (B-010, which this closes for good). The
  documents have a published JSON Schema, shipped in the binary beside the
  OpenAPI one and served at `GET /api/v1/cli-output.schema.json`. An
  exhaustive exit-code table, GENERATED from `internal/taxonomy` and
  carried verbatim by the reference pages, covered by the project's
  semantic-versioning promise: removing a code or renumbering one is a
  breaking change, and a test fails the build in both directions — a code
  the table does not list, or a row nothing can produce. A guaranteed
  non-interactive mode: no command prompts, none requires a terminal, and
  the whole command tree is run with a pipe on standard input to prove it.
  And `--wait` on every command that starts a task on an instance.
- **`tobby sync` triggers a synchronization (FR-014, FR-066).** It was a
  usage error without `--dry-run`, because the store is held open for
  writing by whoever serves it and a second process cannot open it too.
  The right answer was never to open the store: the command now DRIVES the
  instance through `POST /api/v1/sync` — the endpoint behind the
  "Synchronize" button — and says so in its first line of help. `--wait`
  follows the task to a terminal state and exits on the TASK's outcome, so
  a policy refusal on the instance is exit `3` on the command line;
  `--prune` and `--prune=false` are distinct from saying nothing at all.
  The instance is named by `--instance`, `TOBBY_INSTANCE_URL`, or nothing
  at all when the command runs on the instance's own host. The API token
  comes from `TOBBY_API_TOKEN` or `--token-file` and is deliberately not a
  flag: flag values are visible in the process table (NFR-015).
- `TBY-REG-008`: an ingredient asking for a platform the source index does
  not publish. It was a bare `fmt.Errorf` that settled as `TBY-SRV-001` —
  "an internal error occurred", whose corrective action is to search the
  logs for a correlation identifier — for a mistake in the operator's own
  recipe (found while fixing B-020). The message now names both sides of
  the comparison the fix requires: the selectors that matched nothing, and
  the platforms the index actually carries.

### Fixed

- **A synchronization's `platforms:` filter made arm64 unusable** (B-020).
  Both readers of the `os/arch[/variant]` notation rendered each index
  child back into a label and compared strings, which silently made the
  optional variant mandatory — and registries publish their arm64 child
  with variant `v8`, so `linux/arm64`, the spelling of RECIPE-SPEC's own
  example, matched nothing and failed the ingredient. The same defect sat
  behind a second door, the FileSet serving selector. One rule now lives in
  one place, and RECIPE-SPEC §7.1 states it normatively: two independent
  call sites getting it wrong the same way is an under-specified rule, not
  two mistakes.
- **A failed ingredient left no trail** (B-021). The item carried its
  taxonomy code and nothing else: no log record at any level, and the
  wrapped cause dropped on the way to persistence. For codes whose
  corrective action is "follow the correlation identifier in the logs"
  (FR-090), that instruction led to an empty result set. The ingredient
  path now logs with its correlation fields, and the technical cause is a
  field of its own beside the code — never localized, so it matches the log
  record character for character.
- **A restart with a long backlog wedged the task queue** (B-019).
  Resuming sent every active task on a bounded channel that nothing drains
  until after `Open` returns, so more than 256 of them blocked startup
  indefinitely. Resumed tasks now go to a backlog the worker drains ahead
  of the channel.
- **One unresolved FileSet declaration hid all the others** (B-022). The
  refresh abandoned the whole synchronization on the first resolution
  failure, leaving `/files/` empty — including for FileSets already in the
  store — with a single warning line as the only trace, while the function
  it called documented the opposite intent. It now serves what resolved and
  reports each failure. Found by running the packing flow end to end; no
  unit test could see it, because each exercised one declaration at a time.
- **The embedded registry could not write anything on Windows** (B-023).
  distribution's filesystem driver renames its temporary file over the
  target and only then closes it, which Unix allows and Windows answers
  with a sharing violation — and that path is how every manifest revision
  link, every layer link and every tag is stored. Its listing also joined
  keys with the platform separator, which the library's own parsers read
  with the slash-only `path` package: repository enumeration came back
  empty and the garbage collector marked nothing reachable. Both are
  corrected by a driver that wraps the library's, on a single code path
  that behaves identically everywhere rather than a Windows branch nobody
  else would run.
- **FileSet extraction validated paths against one separator** (B-025).
  Entry names and symbolic-link targets were checked for `/` only, while
  the packing side has refused `\` since FR-048. On Windows `..\..\evil`
  and `C:\evil` therefore escaped the §14.5 refusal — containment held,
  because every write goes through an `os.Root`, but the rejection never
  fired, the depth limit miscounted and whiteout markers were materialized
  as ordinary files. Worse for links: `os.Root` contains what is written,
  never what a link points at, so a target the check waved through became
  a real out-of-rootfs symlink left in the cache. The extractor now
  refuses the same spellings the packer does, lexically, so a FileSet
  accepted on the Linux side of a mirror cannot arrive at a Windows
  destination carrying something that destination would have refused.
- **A file server that could never let go of its cache** (B-024). Each
  served FileSet held a directory handle for the process's life with no
  way to release it — and that cache lives inside the transportable store,
  so on Windows, where an open handle is what makes a volume refuse to
  unmount, an instance that had served a single FileSet left the operator
  unable to eject the medium they had just shut it down to carry away — and made an interrupted extraction unrepairable
  while the instance ran. `fileserve.Server` now has `Close`, releases the
  tree it is about to clear, and reports a purge it could not complete
  instead of failing a synchronization that installed everything asked of
  it.
- **"The task is done" did not mean the queue had let go of its files**
  (B-026). The task worker was fire-and-forget and the task's log handle
  was released after the terminal status had been published, so a clean
  shutdown could return while a file under the storage root was still
  open — on a mirror workstation, that is an operator being told the
  medium they are ejecting is in use. `Queue.Wait` now exists, `serve`
  waits for the worker within the same grace period the listener drains
  under, and the log is closed before the status is published.
- **The "secrets never travel" guard was evadable by spelling** (B-027,
  NFR-020). Containment is decided by `filepath.Rel`, which refuses to
  relate paths whose volume names differ — so `\\?\C:\store\creds.json`
  was not "under" `C:\store`, and the startup refusal that keeps a
  credentials file off a medium handed to a courier did not fire. The
  extended-length and device spellings are now normalized, and a
  substituted drive or an administrative share is resolved by asking the
  operating system which path the handle actually names.
- Three smaller Windows defects: an operation-log path naming a volume was
  refused with the platform's opaque errno instead of an actionable
  message (B-028); a Retriever source such as `C:/config/retriever.yaml`
  was dialled as a registry named `C:` (B-029); and FileSet names
  differing only by case, by a trailing dot, or matching a DOS device name
  collided on one cache directory, destroying served content (B-030).

- **An unverified medium was served** (FR-054). "Destination-side
  verification SHALL precede any push, any **serving**, and any local
  write" has three verbs; the push and the local write were enforced and
  the serving was not, so `tobby serve` pointed at a transported store
  mounted `/v2/` and `/files/` at startup and handed out its blobs before
  a single digest had been recomputed. A destination instance holding a
  medium now withholds both surfaces until a verification clears it, and
  says so: `403` with the taxonomy's what/cause/action in the shape each
  surface's clients understand — the OCI error envelope for `docker` and
  `helm`, plain text for `apt` and `dnf` — naming the medium and the
  screen that opens the gate, never a `404` and never a silent `503`. The
  instance stays live and ready, because its interface is what an operator
  needs in order to verify, and `/readyz` states in its body which
  surfaces are closed. The gate opens on a whole medium and on nothing
  else: R-19 made the *push* decision per recipe, but `/v2/` hands out
  blobs and a blob a blocked recipe reaches is exactly the content that
  failed. A passthrough instance and a source-side mirror — whose store
  carries a manifest because it wrote one — are unaffected. There is no
  setting that serves an unverified medium, and no verdict is cached
  across a restart. Locked at both levels, each played fallible first: the
  middleware against the real registry and file handlers, and the wiring
  against the instance `runServe` actually starts — plus the counter-test
  a guard needs in order not to be too wide, which pins the shape crucible
  scenario m1 relies on: a store filled through `/v2/` and carried across
  the gap serves normally, because it never went through a mirror
  synchronization and carries no media manifest.

### Changed

- `tobby export` takes its destination as a POSITIONAL argument
  (`tobby export /media/usb/payload.tar`), symmetric with `tobby import
  <path>`, and `--output` names the report format there as everywhere
  else. ADR-0006 is amended in place: the spelling of a flag is not the
  decision it carries, but the document has to stay true.
- `tobby export --json` and `tobby import --json` become `--output json`,
  the one spelling of the contract. Both commands landed in this
  unreleased series, so no published interface changes.
- The audit record of `tobby user add` and `tobby user passwd` moves from
  standard output to standard error, where every other structured log of
  the CLI already goes. Stdout now carries the report, and a log record
  interleaved with a JSON document makes both unparseable. Collecting the
  trail means redirecting stderr, as `tobby fileset pack` already
  required.

### Security

- An imported layout is treated as untrusted data (NFR-011): archive
  entries are matched against the three shapes the image-spec defines
  before they are read, links, absolute paths and traversals are refused
  naming the offending entry, blobs are addressed by the digest they must
  hash to rather than by any name the archive supplied, and compressed
  archives are refused rather than inflated.
- Three error-taxonomy entries for the serving gate above: `TBY-MED-030`
  (not verified yet), `TBY-MED-031` (a verification is already walking the
  medium) and `TBY-MED-032` (verified and not whole), documented in both
  languages in the published error reference.

## [0.4.2] - 2026-08-22

Hardening release. A point-in-time quality audit was run between
milestone 4 and milestone 5 — method and findings are recorded in
`docs/acceptance/milestone-4-quality-audit.md` — and this release carries
its fixes: two confirmed concurrency defects in the long-lived service
path, an unbounded task history, and a batch of surface and toolchain
hardening. No new features; milestone 5 starts from this baseline.

### Fixed

- Data race between task persistence and the parallel ingredient sync
  (B-016). Ingredient goroutines mutated the task under `syncRecipe`'s
  local mutex while the queue's `save()` marshalled the same fields under
  `q.mu` — two disjoint locks, no happens-before, reproduced with the race
  detector. Mutation and persistence now happen under the same lock by
  construction (`taskSink`), and every published copy of a task deep-copies
  the item slices the runner still owns. Both regression tests were played
  against the original code first and failed there.
- The GC could sweep blobs of an in-flight transfer (B-017). The store
  documented `gcMu` as "content writes hold it shared" but no shared
  acquisition existed anywhere: `WriteBlob` and `PutManifest` now actually
  take the read side — a multi-gigabyte stream holding off the sweeper for
  its whole duration is the FR-044 behaviour, not a regression — and the
  sweep grace period now covers repository links too, closing the window
  where committed layers of a not-yet-tagged manifest were collectable.
  The grace period itself gained the positive test it never had: a fresh
  orphan must survive a sweep and be counted as deferred.
- A panic in a task runner killed the whole service — registry, UI and
  all — and the interrupted task was re-queued at the next start, replaying
  the panic forever. The runner and each ingredient goroutine now recover:
  the task fails with `TBY-SRV-001` and the stack in its log, the process
  survives, and a failed task is terminal, not re-queued.
- `tobby recipe push` surfaced raw transport errors ("dial tcp: connection
  refused") instead of the taxonomy blocks the UI shows for the same
  failure; unreachable registries and rejected credentials now come back
  as `TBY-REG-002`/`TBY-REG-003` with the host named.
- Usage errors (unknown flag, unknown command) exited 1 like operational
  failures instead of the documented 2, and gave no pointer to `--help`.
  Scripts can now tell a mistyped invocation from a failed operation.
- The verified spool was destroyed even when handing the blob to the store
  failed, forcing a re-download of bytes that were already on disk and
  verified. An undrained spool now survives its reader.
- Creating a task while the queue channel was full persisted the task and
  then reported failure, leaving an orphan that the next start re-queued.
  The slot is reserved before anything is written.
- The type assertion on the referrers listing in the sync path was
  unchecked; a `Manifests` implementation without `Referrers` support now
  degrades with an explicit warning — signatures travel by referrers in
  the bundle layout (§12.2), so silence would strand the downstream
  zone — instead of panicking.
- Blob reads on the promotion path ran under a background context and
  could not be interrupted by shutdown; they now carry the task context.

### Added

- Task retention and pagination. Finished tasks are kept to the most
  recent `tasks.keepFinished` (default 500, `0` keeps everything);
  entries, their JSON and their logs are purged together, and pending or
  running tasks are never touched. `/tasks` and `GET /api/v1/tasks` are
  paginated exactly like `/content` (FR-061: same parameter, same page
  size, same navigation), and the tasks screen keeps polling the page the
  operator is looking at. The scheduler no longer enqueues a sync when one
  is already pending — a queued follow-up is what reconciles a stale read,
  a pile of them is not — and the raw task log downloads stream from disk.
- Failed-authentication rate limiting per client origin, applied before
  the password hash is computed: every rejected Basic attempt used to cost
  an argon2id at 64 MiB, an amplification an unauthenticated caller could
  drive at will. Exhausted budgets answer 429 (`TBY-AUTH-012`,
  `Retry-After`) on every surface, and successful machine-surface
  verifications are cached for one minute — keyed by credential hash,
  never the password, invalidated on password change and account removal —
  so a registry client no longer pays argon2id per request.
- Security headers on every UI response, including a Content-Security-
  Policy that allows the vendored inline scripts by SHA-256 hash rather
  than `unsafe-inline` — hashed from the *rendered* output, because
  html/template rewrites scripts on the way through, and a hash of the
  source matches nothing a browser ever sees. The browser suite failed on
  the first attempt and passes on the final one, which is the order those
  two facts are useful in.
- `server.secureCookies` for deployments where TLS terminates at a
  reverse proxy: the session cookie's `Secure` flag was keyed on `r.TLS`
  and silently absent in exactly the deployment the charts document. The
  operator declares the topology; a spoofable forwarding header does not.
- A progress watchdog on blob downloads: a connection that stops
  delivering bytes for two minutes is cancelled and retried — header
  timeouts never covered a frozen body, and the serial worker turned one
  stalled stream into an instance-wide famine. Resume makes the
  cancellation nearly free.
- An idle timeout on the shared listener. Read and write deadlines are
  deliberately still absent: the same listener streams multi-gigabyte
  blobs both ways, and a global deadline would cut a slow pull mid-blob.
- `govulncheck` joins the quality gates (`mise run vuln` and a CI job,
  version pinned and renovate-tracked), and a gitleaks job scans the full
  history in CI — the pre-commit hook only ever protected clones that had
  opted in. The Go toolchain moves to 1.25.13, which clears every
  reachable stdlib finding the audit's scan reported.
- The milestone-3 recipe-engine journey is now an e2e gate: a new hermetic
  topology scenario exercises real cosign verification, foreign-key
  refusal, idempotence and the cascade in CI, and the milestone-2 scenario
  that existed but was wired to nothing runs alongside it.

### Changed

- The README and the landing page caught up with reality: the project had
  shipped four milestones while both still described a design-first
  repository with an example that no longer started. The quick start now
  documents `tobby quickstart` — interactive and non-interactive — and
  every documented command was run before being written down.
- `deploy-pages.yml` was the one workflow still referencing actions by
  mutable tag while holding `pages: write`; it is pinned by full SHA like
  everything else (ADR-0011).

## [0.4.1] - 2026-08-18

### Fixed

- An instance serving the generated fallback certificate could not adopt a
  replacement from the administration screen (FR-082). The certificate
  reader only ever re-read a CONFIGURED path, so an instance that started
  self-signed had none and would have kept serving the fallback while the
  operator saw a success. It refused instead, which was the honest half of
  the answer and not the useful one.

  It now offers a destination inside the state directory — the only place
  a private key may live (R-16) — beside the generated pair rather than
  over it, since the fallback's fingerprint is what an operator pinned
  before the replacement. Adopting is a separate step from writing,
  because skipping it is exactly how "replaced" becomes a lie. An instance
  with neither a configured path nor a state directory still refuses, and
  names the reason.

## [0.4.0] - 2026-08-18

Milestone 4 — use case one: Tobby as a long-lived service between two
connected zones, holding the destination registry at the level the
Retriever asks for.

### Added

- Continuous promotion (4.1, FR-013/026/028/034/035). A configured
  `destination:` is reconciled on a schedule in passthrough mode: only the
  blobs the destination lacks are transferred, signatures are re-verified
  against the local copy before EVERY push rather than once at import, and
  the signed recipes are propagated to the zone cookbook alongside their
  ingredients. Destination names follow the relocation convention, and a
  destination that will not accept them says so before anything moves
  (`TBY-DST-001`). The refresh interval is changeable at runtime, survives
  a restart, and the change is audited as sensitive configuration. The
  write path is deliberately NOT built on source substitution:
  substitution answers where content is read FROM, and applying it to a
  write would send bytes to an endpoint nobody named — unattended, once
  per interval, for as long as the instance lives.
- Registry allowlist (4.2, FR-030), evaluated on the host actually
  contacted — which under substitution is not the one the recipe names —
  and refused before the socket is opened, on every outbound path
  including the destination and HTTPS chart repositories. An absent key
  means no restriction and an empty list means nothing is allowed, as with
  a NetworkPolicy; an undeclared policy is reported as undeclared rather
  than rendered like a satisfied one. Refusals are audited and counted.
- Account lifecycle in the UI and the API (4.3, FR-073/074): accounts can
  be created, re-roled and removed without leaving the tool, with the hash
  always computed by the tool. An instance can never lose its last
  administrator, by deletion or by self-demotion — check and write are
  atomic in the store, so no surface added later can route around it. The
  permission matrix is documented in `docs/rbac-matrix.md` and enforced by
  a table that FAILS when a route is registered without declaring its role
  floor.
- Authentication audit coverage (FR-094): every failed verification of a
  presented credential is recorded and never deduplicated — collapsing
  them would hide the brute force the trail exists to show — successes are
  recorded once per credential and origin per window, and a request
  carrying no credential records nothing, that last one being every OCI
  client's opening probe.
- `docker login`, `helm registry login` and `oras login` are exercised
  against the embedded registry over real sockets, with the role ladder
  checked on the wire (FR-076), and CI installs the clients so the checks
  run instead of skipping.
- Enterprise network (4.4, FR-080/081/082): one outbound transport shared
  by every path — authenticated forward proxies, private certificate
  authorities added WITHOUT ever disabling verification, and server TLS
  with an administrator-supplied certificate or a generated fallback whose
  fingerprint is logged and which reloads on replacement. A test proves no
  outbound path bypasses the shared transport, and its negative proves the
  test itself: with the proxy removed, every path must fail.
- Publishing a recipe from the interface (R-40), the counterpart of
  `tobby recipe push`: the document is validated before anything is sent,
  and the published digest comes with the `cosign sign` command to run
  next. Tobby holds no private key and says so on the screen.
- A network posture screen: what the listener actually presents, its
  fingerprint, SANs and validity, with a self-signed fallback shown as the
  degraded posture it is. Certificate replacement takes files, never text
  fields, and the private key is returned in no form at all — not its
  bytes, not its length, not a digest.
- Reference deployment (4.5): a Helm chart and raw manifests — non-root,
  read-only root filesystem, every capability dropped, seccomp
  `RuntimeDefault`, probes wired, no service-account token mounted. The
  store and the state directory get separate volumes, and the chart
  refuses to render when they would share one.
- Milestone-4 crucible scenarios and a hermetic topology scenario, both
  covering promotion behind an authenticated proxy and a private PKI, an
  off-list destination refused, and a second cycle that moves nothing.

- Fine-grained resume of large downloads (R-29, completing FR-029). A blob
  interrupted at 90 % now restarts at 90 %, not at zero: above
  `transfer.resumeThreshold` (default 64MiB) the bytes are spooled in the
  state directory with their offset and the source's validator, and the
  next attempt asks for the rest with an HTTP `Range` request. It survives
  a killed process, not just a dropped connection. Integrity stays
  blocking — the digest is computed over the whole spool, resumed prefix
  included, before a byte reaches the store — and a source that ignores
  `Range` and answers `200` with the full body is detected and restarted
  rather than concatenated. Per-blob progress appears on the task detail,
  including whether the transfer resumed or restarted. The measurement
  behind the design is recorded in
  `docs/spikes/blob-resume-range-vs-gcr.md`: go-containerregistry cannot
  do partial reads (×10 the useful bytes on a 90 % interruption), so the
  blob GET is issued directly — over the same shared transport, the same
  proxy, the same private authorities and the same keychain as every other
  outbound path, and proved so by `internal/netx`'s wiring test. New
  configuration section `transfer`, new environment variable
  `TOBBY_TRANSFER_RESUME_THRESHOLD`, new error codes `TBY-REG-007` and
  `TBY-STO-003`. **Operational note:** the state volume now temporarily
  holds one copy of each resumable blob — the deployment defaults raise it
  from 1Gi to 20Gi, and `transfer.resumeThreshold: 0` restores the previous
  streaming behavior byte for byte.
- Browser non-regression level (R-38): a deliberately narrow chromedp
  suite under `test/browser`, behind the `browser` build tag with its own
  CI job, covering the class of bug that lives in an attribute the CLIENT
  interprets — where the rendered HTML is right and the handler is right
  and the screen is still broken. Scenarios: the Content and Tasks filter
  forms, all five kind badges and both selects (B-011); the copy toasts
  and boosted navigation (B-001); the theme toggle reaching `<html>`
  (B-004); the task detail updating itself and stopping its own polling
  (B-002); the user-menu pop-under not growing the header (B-005); the
  recipe document's copy and download (R-37). Chrome is taken from the
  environment and NEVER downloaded (NFR-019): with no browser the suite
  skips with an explicit message, and `TOBBY_E2E_REQUIRE_CHROME=1` — which
  CI sets — turns that skip into a failure. The license gate now also
  covers test-only dependencies, so the new tree is checked like any other
  (ADR-0011).

### Fixed

- Trust scopes were matched against two different pattern spaces on the
  two halves of a promotion (B-014). On any registry carrying a port, a
  correctly written scope admitted a recipe at import and then refused it
  before the push with `TBY-SIG-001`, and only listing both spellings
  worked. Canonicalization now happens inside the policy instead of at
  each call site: a third caller could not have guessed which of the two
  forms was expected. Found by the milestone-4 crucible run.
- A Sigstore bundle signature — cosign 3.x's default — verified on the
  zone that fetched it and was gone one hop down (B-015). The verifier
  learned both cosign layouts at milestone 3; the copy had only ever
  learned the tag-attached one, so the referring artifact and the index
  that makes it findable were left behind, and a downstream zone refused
  content its upstream had accepted with "no signature artifact found".
  Signatures travel with content whatever shape they arrive in (§12.2).
  Found by the milestone-3 crucible scenario replayed for this milestone.
- The polled zones of the task screens swapped their response INTO
  themselves instead of replacing it (B-012). `hx-swap="morph:outerHTML"`
  is a swap style htmx only knows once the idiomorph htmx extension is
  registered, and the vendored asset was the bare library with no
  `hx-ext` anywhere: htmx silently fell back to its default innerHTML
  swap, nesting a second `#task-body` inside the first — duplicate ids,
  and an outer zone that kept its polling attributes for ever, so the
  auto-terminating polling never terminated. Now vendoring
  `idiomorph-ext.min.js` 0.7.4 and enabling the extension on the shell.
  Found by the R-38 browser scenario; no server-side test could see it,
  the fragment being byte-for-byte correct.
- File downloads were hijacked by `hx-boost` (B-013). A boosted anchor is
  fetched by the client and swapped into the page, so the recipe document
  (R-37), the raw task log and the OpenAPI document were DISPLAYED as raw
  text instead of downloaded — htmx cancels the navigation before the
  `download` attribute gets a say. `hx-boost="false"` on the three links,
  the same remedy the preference forms already use (ADR-0015 §7).

## [0.3.0] - 2026-08-16

Milestone 3 — the recipe engine: a signed Recipe becomes verified content
in the local store — automatically, completely, and replayable with no
side effect.

### Added

- Recipe engine (roadmap 3.1–3.5): the configured Retriever (HTTP(S) URL,
  OCI reference, or local file) is parsed and validated through the
  recipe-spec Go SDK (strict: unknown field = rejection, actionable
  file/path/constraint errors); every entry resolves from its cookbook —
  exact tags or semver constraints (`12.x`, `^`, `~`, `>=`), highest
  match, never a silent fallback — and lands bit-exactly under its
  relocated path with an optional instance-wide base prefix. All four
  ingredient kinds transfer (ContainerImage with sparse platform
  selection preserving the pinned index digest, HelmChart with offline
  dependency verification, OCIArtifact with artifactType enforcement,
  FileSet), streamed, with bounded parallelism, bounded retries, and
  per-digest new/outdated/up-to-date statuses: a second identical run
  transfers zero bytes.
- Signature verification at entry (roadmap 3.4): cosign key-based, fully
  offline, in **both published layouts** — the classic attached signature
  and the Sigstore bundle that cosign 3.x produces by default, discovered
  through the OCI 1.1 Referrers API or its fallback tag. Publishers pick a
  format; consumers no longer have to. Trust roots are configured inline,
  as files, or as HTTPS URLs fetched at configuration time; multiple keys
  for rotation by overlap.
  Verification is on by default for every recipe; relaxation exists only
  as explicitly declared trust scopes (repository patterns), visible in
  the configuration report, a permanent banner, the logs, and the task
  report — never a silent switch. Recipe and ingredient signature
  artifacts travel with the content.
- Source substitution and cascade (roadmap 3.5): a downstream zone
  fetches nominal references from its upstream zone registry without
  modifying the recipes; the relocated path is invariant across hops;
  logs and the resolution report show nominal and effective endpoints.
  Registry credentials load from a standard dockerconfigjson file.
- FileSet HTTP serving (roadmap 3.6): explicitly enabled, verified
  FileSets are extracted (OCI whiteout semantics, strict path-safety
  rules, decompression-bomb bounds) and served read-only under
  `/files/<name>/` with byte-range support; anonymous read is a
  per-FileSet opt-in, reported like every security reduction.
- Recipes screens and API: `/recipes` with the per-recipe
  source→destination mapping table, the configured Retriever source, and
  the Synchronize action; `/admin/retriever` for the admin view; strict
  API parity (`/api/v1/recipes`, `/api/v1/sync`, `/api/v1/retriever`).
  Synchronizations are tracked tasks with per-ingredient items and a
  resolution report (requested → resolved → digest → status).
- Admin removal of unit-imported content (FR-044 amendment): from the
  repository page or `DELETE /api/v1/content/{repo}`, audit-logged, with
  mark-and-sweep garbage collection preserving shared blobs and attached
  signatures; recipe-managed content shows the action disabled, naming
  the managing recipe. The store now records provenance (recipe-managed,
  unit import, seeded) and the recipe→content graph, and stamps its
  format version with an explicit compatibility policy.
- Guided first start: `tobby quickstart` fills the missing configuration
  step by step (directories, mode, first admin account, config file) and
  offers to serve — never mandatory, flags and environment keep full
  control; configuration validation is now scoped per command.
- Self-service password change: any account changes its own password on
  `/account` (current password required) or through the API mirror,
  audit-logged; other sessions of the account are signed out.
- Helm charts import directly from HTTPS chart repositories
  (`https://…/charts/<name>`), converted to standard OCI chart artifacts
  that `helm pull` reads back unchanged, with the FR-024 dependency
  verification; optional per-operation dependency vendoring produces a
  traced, self-contained chart (original and new digests recorded).
- Releases now also ship `.deb`, `.rpm`, and `.apk` packages (nfpm,
  linux amd64/arm64) inside the same reproducible chain — same
  SHA256SUMS, same SLSA provenance, same double-build gate — installable
  fully offline.
- Crucible scenario m3: real cosign-signed recipes on real nodes —
  verified synchronization, foreign-signature refusal, idempotence,
  FileSet serving with ranges, and a two-hop cascade with unmodified
  recipes and identical relocated paths.
- Trivy integration spike (ADR-0008 exit criterion): measured
  library-vs-binary footprint; recommendation recorded in
  `docs/spikes/trivy-library-vs-binary.md`.
- `tobby recipe push <file> <ref>` (R-36): publishes a recipe to any OCI
  registry, checking it first — which is the difference with a generic
  push tool. It refuses a document that is not a valid recipe, one that
  is not fully pinned (a cookbook holds cooked recipes only), one whose
  name or version contradicts the reference it is published under, and
  any republication of an existing version onto different content — a
  published recipe version is immutable. Republishing identical bytes is
  a no-op, not a conflict. The published digest goes to stdout, ready for
  `cosign sign`; signing stays outside Tobby, which never holds a private
  key. New refusal `TBY-POL-004`. Source substitution deliberately does
  not apply to a publication: it answers where content is read from, and
  letting it redirect a write would publish to an endpoint the author
  never named.
- The recipe document is now readable in the interface (R-37): the
  manifest page of a recipe shows the YAML this instance holds and
  verified on entry — with its digest, a copy button and a download — so
  deriving the next version no longer means leaving the tool for an
  `oras pull`. Deliberately a download and not an editor: a cooked recipe
  is immutable, so the next version is a new document under a new
  `metadata.version`.
- `examples/`: five recipes for software that really crosses into
  restricted zones — Harbor, Keycloak, MetalLB, the OpenTelemetry
  Collector and the VictoriaMetrics operator — plus the Retriever that
  ties them into one zone. Each carries the reasoning behind its
  ingredient list, because `helm template | grep image:` misses four
  distinct classes of image; the VictoriaMetrics operator is the worked
  example of the worst one, where the components live in the operator's
  own compiled defaults. Every digest and platform label was checked
  against the live registries, and a test parses the whole directory with
  the specification SDK so an example cannot drift from what the engine
  accepts.

### Fixed

- The Content and Tasks filters only reacted to their first control
  (B-011): ticking any kind badge but `ContainerImage`, or changing the
  task type, toggled the widget and requested nothing. `from:find <sel>`
  binds the htmx listener to the FIRST matching descendant — the
  attribute reads "listen to the checkboxes" and means "listen to the
  first checkbox". Both forms now listen on the form itself, where a
  descendant's event bubbles. A template guard rejects the pattern:
  `from:find` is allowed only for a selector unique in its file, and a
  filter form must carry an unscoped `change`.
- Copy chips fired one toast per page visited: the layout script re-ran on
  every boosted navigation and stacked its document-level listeners; it now
  wires them exactly once per browser page.
- The task detail reached right after starting an import never refreshed its
  item statuses or badge: the body zone now polls while the task is active,
  with the same auto-terminating, server-decided contract as the task list.
- The language switcher highlighted the language you would switch to instead
  of the current one.
- The theme toggle and language switch had no visible effect under boosted
  navigation: both live on `<html>`, so their forms now force a full page
  load.
- Opening the user menu grew the header bar; the menu is now a pop-under.
- `tobby user` demanded `--mode` although it only uses the state directory:
  configuration validation is now scoped per command.
- Tag tables and the manifest heading showed the total platform count of an
  index even when only a few platforms are local; they now show
  present/total (e.g. `2/16`), in the UI and as `presentPlatforms` in the
  API.
- `tobby config dump` and `tobby version` wrote their output to standard
  error, so redirecting the dump to a file produced an empty file — the
  very command the configuration error message recommends.
- Unit import refused the helm-style `oci://` reference form.
- Unit import of a reference without a tag failed as "not found" on chart
  repositories, which publish versions and no `latest` tag: the highest
  stable semver tag is now resolved and reported.

## [0.2.0] - 2026-08-12

Milestone 2 — user-experience preview: the first complete journey (sign in,
import, track, browse, pull) behind authentication that is on by default.

### Added

- Error taxonomy (`TBY-<domain>-<nnn>`): every user-visible error carries a
  short stable code and a structured bilingual message — what / probable
  cause / corrective action — rendered identically by the web UI, the CLI,
  and the REST API (RFC 9457 problem documents). CLI exit codes follow the
  taxonomy classes (0 success, 1 failure, 2 usage, 3 policy refusal,
  4 verification failure).
- Local authentication, secure by default: argon2id accounts created
  through `tobby user add|passwd|list` (the tool computes the hash), an
  instance refuses to start without an account, session-based sign-in with
  CSRF protection for the web UI, Basic/Bearer for the API and the embedded
  registry (`docker login` works with accounts and static API tokens),
  viewer/operator/admin role gating, and audit events for sign-ins and the
  token lifecycle. Disabling authentication is an explicit opt-in with a
  permanent banner and an audit record.
- Server-rendered web UI (Go templates + a vendored htmx and idiomorph,
  no Node toolchain): bilingual EN/FR from the first screen, dark and
  light themes on CSS design tokens with a WCAG-contrast regression test,
  embedded assets served with ETag revalidation, an operator theme
  override without rebuild.
- Content browsing: repositories grouped by canonical source host with
  search, kind filters and server-side pagination; repository and manifest
  detail down to per-platform presence (sparse indexes shown as such);
  copyable pull commands; identical parameters on the `/api/v1/content`
  mirror endpoints.
- On-demand unit import: bounded remote inspection with per-digest status
  (new / outdated / up-to-date), platform selection, direct-to-storage
  streaming transfer verified against pinned digests at commit, original
  index preserved bit-exactly (sparse when partially selected), Helm chart
  dependency verification (a chart missing an embedded dependency is
  refused, naming it), and per-host insecure-registry opt-in.
- Persistent task queue inside the store: per-item status, task-scoped log
  streams with correlation fields, resumption after interruption (a task
  caught mid-run restarts, never orphaned), live-updating screens through
  self-terminating polling, and full `/api/v1` mirrors including raw log
  download.
- Administration screen for accounts and API tokens (secrets shown exactly
  once), an embedded troubleshooting stub generated from the taxonomy
  (`/help#<code>` anchors), an about page, and a self-served OpenAPI 3.1
  document with a dependency-free HTML viewer.
- Milestone-2 scenarios in both test tiers: the hermetic CI topology and
  the crucible, covering the no-account refusal, anonymous rejection,
  API-driven import, bit-exact digests, authenticated standard-client
  pulls, idempotence, and task resumption across a hard kill.
## [0.1.0] - 2026-08-11

### Added

- Repository governance: license, `CONTRIBUTING.md`, `SECURITY.md`, DCO
  enforcement in CI, issue and pull request templates.
- Application skeleton: configuration precedence (flags > environment >
  YAML file), structured JSON logging, `/healthz` and `/readyz` probes,
  an OpenMetrics endpoint, and graceful shutdown.
- Audit journal foundation and per-run identifier (run ID) propagated
  through logs and the audit trail.
- Embedded OCI registry (CNCF `distribution/distribution` v3 as a library)
  serving read/write on a filesystem backend, with the on-disk storage
  layout following the ingredient-relocation convention (nominal,
  canonicalized source host as repository prefix).
- Quality gates enforced as blocking CI checks from the first commit: unit
  tests with the race detector and anti-flaky double run, per-package
  coverage floors, strict lint with zero suppressions, dependency-license
  compliance, and a Trivy vulnerability scan.
- Release chain groundwork for SLSA Build L3 provenance and signed
  artifacts.

[Unreleased]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.7.1...HEAD
[0.7.1]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.5.2...v0.6.0
[0.5.2]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.4.2...v0.5.0
[0.4.2]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/tobby-fetch/tobby-fetch/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/tobby-fetch/tobby-fetch/releases/tag/v0.1.0
