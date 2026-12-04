// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package taxonomy

import "net/http"

// Stable codes. Grouped by domain: AUTH (authentication and authorization),
// CFG (configuration), VAL (recipe/retriever validation, FR-011), REG
// (source registry access), POL (policy refusals, FR-030), SIG (signature
// and digest verification, FR-033), DST (destination limits, FR-035), STO
// (local store), MED (removable-media transport, FR-054), SCN
// (vulnerability scanning, FR-031/FR-032), INT (on-demand store integrity,
// FR-057), AID (consumption aids, FR-065), DIA (diagnostic bundle,
// FR-095), CLK (clock plausibility, FR-096), STA (instance state
// directory, FR-097), TSK (tasks), SRV (instance itself).
//
// Codes marked "reserved" have no emitter yet: the class is fixed at
// milestone 2 (roadmap directive) so later milestones plug engines into an
// already-published contract. A code is never renumbered or reused.
const (
	// CodeNoAccount is the secure-by-default startup refusal of R-01: the
	// instance never starts with an open UI.
	CodeNoAccount Code = "TBY-AUTH-001"
	// CodeAuthFailed is a failed interactive sign-in. Deliberately
	// parameter-free: the message must not reveal whether the account
	// exists (NFR-015).
	CodeAuthFailed Code = "TBY-AUTH-002"
	// CodeRoleDenied is an action refused to the session's role.
	CodeRoleDenied Code = "TBY-AUTH-003"
	// CodeCSRF is a missing or expired anti-forgery token.
	CodeCSRF Code = "TBY-AUTH-004"
	// CodeSessionExpired is an expired or unknown UI session.
	CodeSessionExpired Code = "TBY-AUTH-005"
	// CodePasswordCurrent is a failed current-password check on a
	// self-service password change (R-34, FR-061). Deliberately
	// parameter-free, like CodeAuthFailed: the message never reveals
	// account details (NFR-015).
	CodePasswordCurrent Code = "TBY-AUTH-006" //nolint:gosec // G101: a stable error code, not a credential
	// CodePasswordInvalid is a rejected new password on a self-service
	// password change: empty, identical to the current one, or its
	// confirmation does not match.
	CodePasswordInvalid Code = "TBY-AUTH-007" //nolint:gosec // G101: a stable error code, not a credential
	// CodeAccountInvalid is a rejected account creation or update
	// (FR-073): empty name, unknown role, empty or mistyped password.
	// Deliberately parameter-free — the submitted name is echoed by the
	// form, not by the message.
	CodeAccountInvalid Code = "TBY-AUTH-008"
	// CodeAccountExists is an account creation whose name is already
	// taken (FR-073).
	CodeAccountExists Code = "TBY-AUTH-009"
	// CodeAccountUnknown is an account operation targeting a name this
	// instance does not know (FR-073). Distinct from the generic 404: the
	// corrective action is an account one.
	CodeAccountUnknown Code = "TBY-AUTH-010"
	// CodeLastAdmin refuses the removal or the demotion of the last
	// administrator (FR-073, FR-074): the instance would become
	// unmanageable, and FR-005 makes it refuse to start with no account at
	// all. A policy refusal, like every other secure-by-default barrier.
	CodeLastAdmin Code = "TBY-AUTH-011"
	// CodeAuthRateLimited throttles a network origin that keeps failing
	// authentication (v0.4.2 hardening): every failed password check
	// costs a deliberately expensive argon2id computation, so unbounded
	// failures are a denial-of-service lever against the instance
	// itself, not just a brute-force risk. Operational, not policy: the
	// client broke no rule — it has to wait. Deliberately parameter-free,
	// like CodeAuthFailed: the message must reveal nothing about
	// accounts or thresholds (NFR-015).
	CodeAuthRateLimited Code = "TBY-AUTH-012"

	// CodeTokenExpired is a static token presented after its expiry (FR-072
	// amendment, R-14). Distinct from CodeAuthFailed — the corrective action
	// is a new token, not a corrected one — and parameter-free like it: the
	// message names no token (NFR-015).
	CodeTokenExpired Code = "TBY-AUTH-013" //nolint:gosec // G101: a stable error code, not a credential
	// CodeOIDCFailed is a federated OIDC sign-in whose callback did not
	// validate — state, nonce, PKCE verifier, signature, issuer or audience
	// (FR-070). The precise check goes to the logs only.
	CodeOIDCFailed Code = "TBY-AUTH-014"
	// CodeSAMLFailed is a SAML response refused by the service provider —
	// unsigned, replayed, IdP-initiated, outside its validity window, or
	// naming another audience, destination or issuer (FR-071). The precise
	// check goes to the logs only.
	CodeSAMLFailed Code = "TBY-AUTH-015"
	// CodeIDPUnreachable is a federated sign-in that could not reach its
	// identity provider (FR-078, R-20): discovery, key set, token endpoint
	// or metadata URL. Never a total blockage — the local methods stay
	// available and the sign-in page says so.
	CodeIDPUnreachable Code = "TBY-AUTH-016"
	// CodeFederatedNoRole is a federated identity that authenticated but
	// matches no group of the role mapping (FR-074): refused, never
	// defaulted to viewer.
	CodeFederatedNoRole Code = "TBY-AUTH-017"
	// CodeFederatedThrottled refuses a federated sign-in started too often
	// from one network origin (B-049): every start holds server memory for
	// the round trip and may contact the identity provider, and it is
	// unauthenticated, so its rate is bounded per origin like failed
	// authentications (TBY-AUTH-012). Operational, parameter-free but for
	// the provider name.
	CodeFederatedThrottled Code = "TBY-AUTH-018"
	// CodeLocalNameReserved refuses a local account or token name holding
	// ":", the separator of federated identity keys ("oidc:<sub>",
	// "saml:<NameID>"): two principals never share a name in the audit
	// trail (FR-094).
	CodeLocalNameReserved Code = "TBY-AUTH-019"
	// CodePasswordPolicy refuses a new password that breaks the instance's
	// password policy (auth.password, FR-075), naming every broken rule.
	CodePasswordPolicy Code = "TBY-AUTH-020" //nolint:gosec // G101: a stable error code, not a credential

	// CodeConfigInvalid is a rejected configuration (FR-003 validation).
	CodeConfigInvalid Code = "TBY-CFG-001"
	// CodeSecretInStore is the NFR-020 startup refusal: a configured
	// secret path resolves inside the transportable store. A policy
	// refusal, like every other secure-by-default barrier — the
	// configuration is perfectly well-formed, it is the placement that is
	// forbidden, and no opt-out exists because the medium leaves the site.
	CodeSecretInStore Code = "TBY-CFG-002" //nolint:gosec // G101: a stable error code, not a credential

	// CodeProxyInvalid is an unusable outbound proxy configuration
	// (FR-080). Parameters name the setting and the credential-free
	// proxy URL — never the credentials, which have no path here.
	CodeProxyInvalid Code = "TBY-NET-001"
	// CodeTrustStore is a configured certificate authority that cannot
	// be loaded or that contributes nothing (FR-081).
	CodeTrustStore Code = "TBY-NET-002"
	// CodeServerTLS is an unusable listener certificate (FR-082):
	// missing file, mismatched key, unparseable PEM.
	CodeServerTLS Code = "TBY-NET-003"
	// CodeServerCertReplace refuses a certificate replacement submitted
	// from the administration surfaces (FR-082). Distinct from
	// CodeServerTLS on purpose: that one describes an instance that
	// cannot serve, this one an instance that is still serving —
	// nothing was written, and the previous certificate is untouched.
	CodeServerCertReplace Code = "TBY-NET-004"

	// CodeValidation is a rejected recipe/retriever file: file, path,
	// violated constraint (FR-011). Reserved: emitter lands at milestone 3.
	CodeValidation Code = "TBY-VAL-001"

	// CodeBadReference is an unparseable image/chart reference.
	CodeBadReference Code = "TBY-REG-001"
	// CodeRegistryUnreachable is a source registry that cannot be reached.
	CodeRegistryUnreachable Code = "TBY-REG-002"
	// CodeRegistryAuth is a source registry refusing authentication.
	CodeRegistryAuth Code = "TBY-REG-003"
	// CodeInspectTimeout is a remote inspection exceeding its deadline —
	// deliberately distinct from CodeRegistryUnreachable.
	CodeInspectTimeout Code = "TBY-REG-004"
	// CodeRefNotFound is a reference missing on the source registry.
	CodeRefNotFound Code = "TBY-REG-005"
	// CodeVersionResolve is a version expression no available tag
	// satisfies (FR-021): never a silent fallback.
	CodeVersionResolve Code = "TBY-REG-006"
	// CodeRangeUnusable is a source whose partial responses do not add up
	// while a large blob is being resumed (FR-029): a 206 that starts at
	// the wrong byte, a Content-Range contradicting the manifest, a
	// refused range, or content that changed between two attempts.
	// Operational, not a verification verdict: nothing has been proven
	// wrong about the content — the conversation about it broke.
	CodeRangeUnusable Code = "TBY-REG-007"
	// CodePlatformMissing is an ingredient asking for a platform the
	// source index does not carry (FR-022, RECIPE-SPEC §7.1). It used to
	// be a bare fmt.Errorf, so an operator whose recipe named one
	// platform too many read TBY-SRV-001 — "an internal error occurred",
	// whose corrective action is to search the logs for a correlation
	// identifier — for a mistake in their own document (found while
	// fixing B-020). Operational and not a policy refusal: nothing was
	// forbidden, the content asked for is simply not published.
	CodePlatformMissing Code = "TBY-REG-008"

	// CodeNotAllowlisted is the pre-transfer allowlist refusal (FR-030).
	// Reserved: emitter lands at milestone 4.
	CodeNotAllowlisted Code = "TBY-POL-001"
	// CodeRecipeManaged refuses individual removal of recipe-managed
	// content (FR-044 amendment): it goes away by removing the recipe.
	CodeRecipeManaged Code = "TBY-POL-002"
	// CodeSeedContent refuses UI/API removal of seeded content — pushed
	// through /v2/ by a standard client: the FR-044 amendment scopes
	// individual removal to unit-import provenance only.
	CodeSeedContent Code = "TBY-POL-003"
	// CodeTagImmutable refuses to republish a cooked recipe tag onto
	// different content (RECIPE-SPEC §8: a cooked recipe is immutable —
	// any change, even a single digest, requires a new metadata.version).
	CodeTagImmutable Code = "TBY-POL-004"
	// CodeUnitImportDisabled refuses a unit import or a local packing on an
	// instance hardened with hardening.disableUnitImport (FR-098, R-17):
	// the import screen and API, and every packing surface, the command
	// line included (package hardening, fileserve.PackProblem).
	CodeUnitImportDisabled Code = "TBY-POL-005"
	// CodeRegistryPushDisabled refuses a push to the embedded registry on an
	// instance hardened with hardening.disableRegistryPush (FR-098), in the
	// OCI DENIED envelope on /v2/ (hardening.Registry).
	CodeRegistryPushDisabled Code = "TBY-POL-006"

	// CodeSignature is a recipe signature that no trust root applying to
	// the recipe validates (FR-033). Optional parameters (B-057):
	// "reserved" names a configured root that does verify the signature
	// but does not apply here (name and fingerprint), "reservedto" the
	// scopes that root is reserved to (empty for a root of the default
	// set).
	CodeSignature Code = "TBY-SIG-001"
	// CodeDigestMismatch is fetched content not matching its pinned digest
	// (FR-033). Reserved: emitter lands at milestone 3.
	CodeDigestMismatch Code = "TBY-SIG-002"
	// CodeArtifactType is an OCIArtifact whose fetched artifactType does
	// not match the recipe's declaration (RECIPE-SPEC §7.3 — anti
	// tag-reuse and repository confusion).
	CodeArtifactType Code = "TBY-SIG-003"

	// CodeDestinationLimit is a pre-push refusal naming the destination's
	// limit (FR-035). Reserved: emitter lands at milestone 3.
	CodeDestinationLimit Code = "TBY-DST-001"

	// CodePackInput is a FileSet packing request Tobby cannot act on
	// (FR-048): a source that is not a readable directory, a directory
	// with nothing in it, an unusable FileSet name or version, or a tree
	// that changed while it was being packed. About the request, not
	// about the safety of its content.
	CodePackInput Code = "TBY-FIL-001"
	// CodePackUnsafe is a local file tree carrying an entry the FileSet
	// extraction rules refuse (RECIPE-SPEC §14.5, NFR-011): a symbolic
	// link escaping the root, a setuid bit, a device node, a name the
	// layer format reads as a whiteout, or a tree beyond the extraction
	// limits. Refused at packing time, where the operator can still fix
	// the tree, rather than admitted into a FileSet that fails to
	// extract later.
	CodePackUnsafe Code = "TBY-FIL-002"
	// CodePackNotAllowed is a packing request from the API or the UI
	// naming a directory outside the configured pack roots (FR-048,
	// FR-075). Nothing is wrong with the tree: these surfaces reach the
	// host filesystem only where the configuration says they may, and no
	// root configured means none.
	CodePackNotAllowed Code = "TBY-FIL-003"

	// CodeChartDependency is a Helm chart whose declared dependency is not
	// embedded in the package (FR-024): unusable offline, the import fails
	// naming the missing dependency.
	CodeChartDependency Code = "TBY-CHT-001"

	// CodeStoreRead is a failed read of the local store.
	CodeStoreRead Code = "TBY-STO-001"
	// CodeStoreWrite is a failed write to the local store.
	CodeStoreWrite Code = "TBY-STO-002"
	// CodeResumeSpool is a failed write to the partial-download area of
	// the state directory (FR-029). Deliberately distinct from
	// CodeStoreWrite: the two directories have different owners, different
	// sizing and different corrective actions, and sending an operator to
	// check the store when the state disk is full sends them to the wrong
	// machine — sometimes literally (R-16).
	CodeResumeSpool Code = "TBY-STO-003"
	// CodeInsufficientSpace is the FR-055 pre-flight refusal: the
	// projected write does not fit in the target's free space minus the
	// configured safety margin. It is raised BEFORE any transfer, and it
	// states the shortfall in bytes — an operator who has to guess how
	// much to free will free the wrong amount.
	CodeInsufficientSpace Code = "TBY-STO-004"
	// CodeFileTooLarge is the FR-055 file-size refusal: the target's
	// filesystem was positively identified and cannot hold the largest
	// file the operation would write — FAT32's 4 GiB ceiling, single-tar
	// export archives included. It also carries the mid-write failure of
	// the same condition, so the pre-flight refusal and the write that
	// slipped past it (a medium swapped between the check and the run)
	// read as one problem rather than two.
	CodeFileTooLarge Code = "TBY-STO-005"

	// Removable-media transport (FR-050, FR-054, ADR-0006). The medium is
	// a store that changed hands: everything it says about itself is a
	// claim until the destination has re-hashed it, so every code below
	// names the file the claim was about — the FR-054 acceptance is
	// "detected and blocks the push, NAMING the file".
	//
	// CodeMediaManifestMissing is a transported store carrying no media
	// manifest at all. Globally blocking with no override (FR-054
	// amendment R-19): without the inventory there is nothing to reason
	// about.
	CodeMediaManifestMissing Code = "TBY-MED-001"
	// CodeMediaManifestUnreadable is a media manifest that cannot be read
	// as one: truncated, unparseable, or internally inconsistent (a path
	// escaping the store, a duplicated inventory entry). Globally
	// blocking with no override.
	CodeMediaManifestUnreadable Code = "TBY-MED-002"
	// CodeMediaFormatUnsupported is a media manifest whose own format
	// version this build does not read.
	CodeMediaFormatUnsupported Code = "TBY-MED-003"
	// CodeMediaStoreFormat is a medium whose store layout version this
	// build does not read (R-26, the store's own compatibility policy,
	// restated for the medium so the refusal names both versions before
	// anything is opened).
	CodeMediaStoreFormat Code = "TBY-MED-004"
	// CodeMediaGraphAltered is a medium whose recipe graph
	// (meta/recipes.json) does not match its inventory entry. Globally
	// blocking with no override: the graph IS the reachability set, so an
	// altered one makes every per-recipe verdict meaningless.
	CodeMediaGraphAltered Code = "TBY-MED-005"
	// CodeMediaZoneMismatch is a medium addressed to another zone.
	// Globally blocking, admin-overridable and audited (FR-054, FR-094):
	// an anti-accident guard, not a security control.
	CodeMediaZoneMismatch Code = "TBY-MED-006"
	// CodeMediaStale is a medium older than the last import recorded for
	// its zone (R-28). Globally blocking, admin-overridable and audited;
	// like the zone guard it prevents an accident — re-importing last
	// month's medium — and not an attack, since the manifest is unsigned.
	CodeMediaStale Code = "TBY-MED-007"

	// CodeMediaFileMissing is a file a recipe reaches that the medium does
	// not carry. Blocks that recipe whole, no override (R-19).
	CodeMediaFileMissing Code = "TBY-MED-010"
	// CodeMediaFileSize is a covered file whose size differs from its
	// inventory entry.
	CodeMediaFileSize Code = "TBY-MED-011"
	// CodeMediaFileDigest is a covered file whose content does not hash to
	// its inventory entry — the truncated or corrupted blob of the FR-054
	// acceptance.
	CodeMediaFileDigest Code = "TBY-MED-012"
	// CodeMediaFileUninventoried is a file a recipe reaches that the
	// inventory does not list: the manifest cannot vouch for it, so it is
	// treated as an integrity failure of that recipe rather than as
	// extraneous content.
	CodeMediaFileUninventoried Code = "TBY-MED-013"
	// CodeMediaContentUnreadable is a reachable manifest or index on the
	// medium that cannot be parsed, so the walk cannot establish what the
	// recipe reaches.
	CodeMediaContentUnreadable Code = "TBY-MED-014"
	// CodeMediaContentAddress is a blob whose bytes do not hash to the
	// digest its own path claims — content-addressed storage disagreeing
	// with itself, independently of what the inventory says.
	CodeMediaContentAddress Code = "TBY-MED-015"
	// CodeMediaIngredientsDisagree is a recipe whose ingredient list in
	// the medium's bookkeeping (meta/recipes.json, meta/media.json) is not
	// the one its signed recipe document pins: an ingredient the document
	// does not name, a different digest or location, or a document of
	// another recipe. The bookkeeping is unsigned (ADR-0006), so only the
	// signed document decides what a delivery is; the recipe is blocked
	// whole, no override (R-19).
	CodeMediaIngredientsDisagree Code = "TBY-MED-016"

	// CodeMediaUncovered reports a file under manifest coverage that the
	// inventory does not list. Non-blocking: it is never pushed (FR-054).
	CodeMediaUncovered Code = "TBY-MED-020"
	// CodeMediaUnreachable reports an inventoried file no recipe reaches.
	// Non-blocking: it is never pushed (FR-054).
	CodeMediaUnreachable Code = "TBY-MED-021"
	// CodeMediaMetadataAltered reports a covered meta/ bookkeeping file —
	// other than the recipe graph, which blocks globally — that does not
	// match its inventory entry. Non-blocking: nothing is pushed from it.
	CodeMediaMetadataAltered Code = "TBY-MED-022"
	// CodeMediaFileSetCache reports a FileSet extraction cache carried by
	// the medium (meta/fileserve, outside coverage since B-060): never
	// hashed, never served, discarded and rebuilt from the verified blobs
	// by a serving destination. Non-blocking, and reported so that a tree
	// nothing hashes does not cross the gap without a trace (A9 of the
	// milestone-7 review).
	CodeMediaFileSetCache Code = "TBY-MED-023"

	// The serving half of FR-054. "Destination-side verification SHALL
	// precede any push, any serving, and any local write": the push and
	// the local write are refused by the engine, and these two are what a
	// client asking the registry or the file surface of a destination
	// instance for content it has not verified gets back. They are
	// answers to a REQUEST, never task outcomes — which is why they carry
	// the surface that was refused and, above all, the way out.
	//
	// CodeMediaUnverified is a destination instance holding a transported
	// medium nothing has verified yet.
	CodeMediaUnverified Code = "TBY-MED-030"
	// CodeMediaVerificationRunning is a second verification asked for
	// while one is already walking the medium. Re-hashing a disk twice at
	// once halves both runs and answers nothing new.
	CodeMediaVerificationRunning Code = "TBY-MED-031"
	// CodeMediaNotCleared is a medium that HAS been verified and did not
	// come out whole. Serving stays closed: unlike the push decision,
	// which R-19 takes recipe by recipe, serving is a property of the
	// store as a whole — /v2/ and /files/ hand out blobs, and a blob a
	// blocked recipe reaches is exactly the byte range that failed.
	CodeMediaNotCleared Code = "TBY-MED-032"
	// CodeMediaOutsideVerified is a request to an OPEN gate for something
	// the verification did not clear: content no pushable recipe reaches,
	// or a write (B-063). A guarded instance serves the verified set and
	// nothing else, read-only.
	CodeMediaOutsideVerified Code = "TBY-MED-033"
	// CodeMediaNothingCleared is a medium whose verification cleared no
	// content at all — its manifest lists no recipe, so the verdict is
	// "pushable" with nothing to push. Serving stays closed (B-063): such
	// a medium used to open the gate and serve its whole store, none of it
	// hashed.
	CodeMediaNothingCleared Code = "TBY-MED-034"

	// CodeResetConfirmation is a store reset submitted without the exact
	// typed confirmation FR-046 requires. Distinct from a validation
	// error: nothing about the request is malformed — the operator was
	// asked to type a word and did not.
	CodeResetConfirmation Code = "TBY-STO-006"

	// CodeLayoutInvalid is a directory or archive that is not a usable
	// OCI image layout (FR-051): no marker file, an index that does not
	// parse, a blob that does not hash to the digest addressing it.
	CodeLayoutInvalid Code = "TBY-LAY-001"
	// CodeLayoutUnsafe is a layout archive carrying an entry that has no
	// place in one — an absolute path, a traversal, a link (NFR-011). A
	// verification failure, not an operational one: an archive shaped
	// like that is not a damaged transfer, it is a hostile one.
	CodeLayoutUnsafe Code = "TBY-LAY-002"
	// CodeLayoutTarget is an export destination that already exists and
	// was not explicitly allowed to be replaced.
	CodeLayoutTarget Code = "TBY-LAY-003"

	// Vulnerability scanning (FR-031, FR-032, ADR-0008 — milestone 6).
	// Item-level verdicts and degraded modes; the 02x codes are
	// non-blocking notes, on the MED-02x pattern.
	//
	// CodeScannerUnavailable is the degraded mode of FR-031: no usable
	// scanner binary. Never silent — banner, log record, metric, and every
	// item reported not scanned with this code.
	CodeScannerUnavailable Code = "TBY-SCN-001"
	// CodeScannerUnverified is a scanner binary whose digest does not match
	// its pin: it is never executed (FR-031).
	CodeScannerUnverified Code = "TBY-SCN-002"
	// CodeScanDBMissing is the absent-database degraded mode of FR-032
	// (R-13): explicit and visible, never silent.
	CodeScanDBMissing Code = "TBY-SCN-003"
	// CodeScanDBStale is a vulnerability database older than scan.maxDbAge
	// (R-13): reported on every surface, and a refusal when
	// scan.maxDbAgeAction is block.
	CodeScanDBStale Code = "TBY-SCN-004"
	// CodeScanPolicyBlocked is an item refused by a blocking scan policy
	// (FR-031): findings at or above the threshold that no exception
	// covers.
	CodeScanPolicyBlocked Code = "TBY-SCN-005"
	// CodeScanPolicyAdvisory reports the same violation under the advisory
	// default: the item proceeds, the finding stays visible. Non-blocking.
	CodeScanPolicyAdvisory Code = "TBY-SCN-006"
	// CodeScanFailed is a scan the scanner started and could not finish —
	// the item is reported not scanned.
	CodeScanFailed Code = "TBY-SCN-007"
	// CodeScanDBFuture is a vulnerability database whose recorded build
	// time lies beyond this instance's clock, past the tolerated skew
	// (R-13): its age cannot be stated, so it is treated as stale — on
	// every surface, and a refusal when scan.maxDbAgeAction is block.
	CodeScanDBFuture Code = "TBY-SCN-008"
	// CodeScanDBRefused is a vulnerability database that IS in the store but
	// arrived through a recipe the scanner does not accept it from: not
	// tobby-system, not signed and verified, or admitted under a trust
	// scope (FR-054, B-100). The scanner stays degraded exactly as for an
	// absent database — the refusal is a security rule — but the report
	// says "present, refused", not "absent".
	CodeScanDBRefused Code = "TBY-SCN-009"
	// CodeScanRecipeThresholdIgnored reports a recipe annotation that would
	// have RAISED the threshold: a recipe can only harden a zone's policy
	// (RECIPE-SPEC §10.4). Non-blocking.
	CodeScanRecipeThresholdIgnored Code = "TBY-SCN-020"
	// CodeScanExceptionExpired reports an exception past its expiry: it no
	// longer applies. Non-blocking by itself — the finding it covered is
	// evaluated again.
	CodeScanExceptionExpired Code = "TBY-SCN-021"
	// CodeScanUnscored reports findings of UNKNOWN severity with no CVSS
	// score: never compared with the threshold, never dropped (FR-031
	// amendment). Non-blocking.
	CodeScanUnscored Code = "TBY-SCN-022"
	// CodeScanDetectedImage reports an ingredient declared as something
	// other than a container image and scanned as one, because its content
	// is one (ADR-0017): the declared kind never decides what is scanned.
	// Non-blocking by itself — the verdict beside it decides.
	CodeScanDetectedImage Code = "TBY-SCN-023"
	// CodeScanOutOfScope reports an ingredient declared as something other
	// than a container image whose content holds none (ADR-0017): it is not
	// scanned, and says so. Non-blocking.
	CodeScanOutOfScope Code = "TBY-SCN-024"
	// CodeScanSystemAdvisory reports an image found in the signed
	// tobby-system recipe — the scanner's own delivery — evaluated under an
	// advisory policy whatever the mode: the deliveries that arm the
	// scanner are never refused by it, or the zone could never arm one
	// (ADR-0017). Non-blocking.
	CodeScanSystemAdvisory Code = "TBY-SCN-025"
	// CodeScanExceptionOutOfScope reports an exception whose identifier
	// matches a finding but whose scope (digest, repository, recipe)
	// excludes the item: it does not apply here, and the report says why
	// the item is still judged on the finding (FR-031 amendment, R-15).
	// Non-blocking by itself.
	CodeScanExceptionOutOfScope Code = "TBY-SCN-026"
	// CodeScanVEXInvalid is a configured OpenVEX document that cannot be
	// read or validated: the instance refuses to start (FR-031 amendment,
	// R-15), naming the file. Also the refusal of `tobby scan exceptions`
	// reading the same configuration.
	CodeScanVEXInvalid Code = "TBY-SCN-027"
	// CodeScanExceptionUnbounded reports a Retriever exception without
	// expiry, applied but stated as unbounded until the v1 format makes the
	// expiry mandatory there too (FR-031 amendment, R-15). Non-blocking.
	CodeScanExceptionUnbounded Code = "TBY-SCN-028"

	// On-demand store integrity verification (FR-057, R-31 — milestone
	// 6). Read-only: every code reports, none repairs; signatures that no
	// longer verify reuse CodeSignature, which names the scope.
	//
	// CodeIntegrityBlobDigest is a blob whose bytes do not hash to the digest
	// it is stored under, found by an on-demand verification (FR-057, R-31).
	CodeIntegrityBlobDigest Code = "TBY-INT-001"
	// CodeIntegrityIncomplete is a manifest reachable from a recorded recipe
	// that references content the store does not hold (FR-057).
	CodeIntegrityIncomplete Code = "TBY-INT-002"
	// CodeIntegrityOrphan reports content no recipe and no protected root
	// reaches (FR-057, FR-045). Non-blocking: listed, never deleted by the
	// verification.
	CodeIntegrityOrphan Code = "TBY-INT-003"
	// CodeIntegrityRunning is a second on-demand verification asked for while
	// one is running: one at a time (FR-057).
	CodeIntegrityRunning Code = "TBY-INT-004"
	// CodeIntegrityUnreadable is a manifest or index in the store that cannot
	// be parsed, so the walk cannot establish what it reaches (FR-057).
	CodeIntegrityUnreadable Code = "TBY-INT-005"
	// CodeIntegrityCancelled is a verification an operator cancelled before
	// it reached a verdict (FR-057): it reports nothing about the store.
	CodeIntegrityCancelled Code = "TBY-INT-006"

	// Milestone 7 — reserved at the opening of the milestone. No emitter
	// yet: each track wires its own codes and drops the "Reserved" marker
	// of the reference pages when it does.
	//
	// CodeAidsNoRegistry refuses to generate a consumption aid on an
	// instance that names no registry the zone pulls from: neither
	// destination.registry nor consumption.registry (FR-065 amendment, 7.1).
	CodeAidsNoRegistry Code = "TBY-AID-001"
	// CodeDiagnosticsFailed is a diagnostic bundle that could not be
	// produced (FR-095, R-30).
	CodeDiagnosticsFailed Code = "TBY-DIA-001"
	// CodeDiagnosticsRedaction is a diagnostic bundle aborted because a
	// member still held a secret value the instance knows: redaction fails
	// closed (FR-095). Names the member, never the secret.
	CodeDiagnosticsRedaction Code = "TBY-DIA-002"
	// CodeDiagnosticsBusy refuses a diagnostic bundle requested while
	// another is being built: one at a time (FR-095).
	CodeDiagnosticsBusy Code = "TBY-DIA-003"
	// CodeClockBeforeBuild reports a local clock earlier than the build time
	// of the running binary beyond the tolerance (FR-096, R-32).
	// Non-blocking: it warns and records.
	CodeClockBeforeBuild Code = "TBY-CLK-001"
	// CodeClockBeforeMedium reports a local clock earlier than the
	// resolution time of the medium being opened beyond the tolerance
	// (FR-096). Non-blocking.
	CodeClockBeforeMedium Code = "TBY-CLK-002"
	// CodeStateLayoutUnknown refuses to start on a state directory whose
	// layout version this build does not know (FR-097, R-27).
	CodeStateLayoutUnknown Code = "TBY-STA-001"
	// CodeStatePermissions refuses to start on a state directory whose
	// secret entry is readable by every user of the host (FR-097,
	// NFR-020); group access, which a volume's fsGroup grants, is
	// tolerated.
	CodeStatePermissions Code = "TBY-STA-002"
	// CodeStateIdentityMissing reports an identity entry of the state
	// directory missing at startup — accounts, certificate, import record —
	// typically after an incomplete restore (FR-097). Non-blocking by
	// itself.
	CodeStateIdentityMissing Code = "TBY-STA-003"

	// CodeTaskNotFound is a task identifier unknown to this instance.
	CodeTaskNotFound Code = "TBY-TSK-001"

	// CodeInternal is the unexpected internal error; the correlation
	// identifier is the pointer into the logs (FR-090).
	CodeInternal Code = "TBY-SRV-001"
	// CodeNotFound is a UI page or API resource that does not exist.
	CodeNotFound Code = "TBY-SRV-002"
	// CodeUnreachable is the client-side "instance unreachable" condition
	// rendered by the UI shell on transport failure; catalogued so the
	// troubleshooting guide documents it. Never served by the instance.
	CodeUnreachable Code = "TBY-SRV-003"
	// CodeRequestTooLarge is a request body over its endpoint's bound,
	// refused before it is parsed (NFR-023): limit is the bound, in
	// bytes.
	CodeRequestTooLarge Code = "TBY-SRV-004"
	// CodeUnsupportedMediaType is a request body whose declared
	// Content-Type is not the one its endpoint decodes (B-069): type is
	// what was declared, want what the endpoint accepts. On the API it is
	// what keeps a page of another origin from posting a document without
	// a CORS preflight.
	CodeUnsupportedMediaType Code = "TBY-SRV-005"
)

var catalog = map[Code]Entry{
	CodeNoAccount:       {Code: CodeNoAccount, Class: ClassPolicy},
	CodeAuthFailed:      {Code: CodeAuthFailed, Class: ClassOperational, HTTPStatus: http.StatusUnauthorized},
	CodeRoleDenied:      {Code: CodeRoleDenied, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"role"}},
	CodeCSRF:            {Code: CodeCSRF, Class: ClassOperational, HTTPStatus: http.StatusForbidden},
	CodeSessionExpired:  {Code: CodeSessionExpired, Class: ClassOperational, HTTPStatus: http.StatusUnauthorized},
	CodePasswordCurrent: {Code: CodePasswordCurrent, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity},
	CodePasswordInvalid: {Code: CodePasswordInvalid, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity},
	CodeAccountInvalid:  {Code: CodeAccountInvalid, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity},
	CodeAccountExists:   {Code: CodeAccountExists, Class: ClassOperational, HTTPStatus: http.StatusConflict, Params: []string{"name"}},
	CodeAccountUnknown:  {Code: CodeAccountUnknown, Class: ClassOperational, HTTPStatus: http.StatusNotFound, Params: []string{"name"}},
	CodeLastAdmin:       {Code: CodeLastAdmin, Class: ClassPolicy, HTTPStatus: http.StatusConflict, Params: []string{"name"}},
	CodeAuthRateLimited: {Code: CodeAuthRateLimited, Class: ClassOperational, HTTPStatus: http.StatusTooManyRequests},

	CodeTokenExpired:      {Code: CodeTokenExpired, Class: ClassOperational, HTTPStatus: http.StatusUnauthorized},
	CodeOIDCFailed:        {Code: CodeOIDCFailed, Class: ClassOperational, HTTPStatus: http.StatusUnauthorized, Params: []string{"provider"}},
	CodeSAMLFailed:        {Code: CodeSAMLFailed, Class: ClassOperational, HTTPStatus: http.StatusUnauthorized, Params: []string{"provider"}},
	CodeIDPUnreachable:    {Code: CodeIDPUnreachable, Class: ClassOperational, HTTPStatus: http.StatusBadGateway, Params: []string{"provider"}},
	CodeFederatedNoRole:   {Code: CodeFederatedNoRole, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"provider"}},
	CodeLocalNameReserved: {Code: CodeLocalNameReserved, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"name"}},
	CodePasswordPolicy: {Code: CodePasswordPolicy, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity,
		Params: []string{"minLength", "short", "long", "classes", "passphrase", "unique", "name", "forbidden"}},
	CodeFederatedThrottled: {Code: CodeFederatedThrottled, Class: ClassOperational, HTTPStatus: http.StatusTooManyRequests, Params: []string{"provider"}},

	CodeConfigInvalid: {Code: CodeConfigInvalid, Class: ClassOperational, Params: []string{"detail"}},
	// Never served over HTTP: the instance refuses to start, so there is
	// no listener to answer with it.
	CodeSecretInStore: {Code: CodeSecretInStore, Class: ClassPolicy, Params: []string{"paths", "root"}},

	CodeProxyInvalid: {Code: CodeProxyInvalid, Class: ClassOperational, Params: []string{"setting", "proxy"}},
	CodeTrustStore:   {Code: CodeTrustStore, Class: ClassOperational, Params: []string{"source"}},
	CodeServerTLS:    {Code: CodeServerTLS, Class: ClassOperational, Params: []string{"source"}},
	// 422: the submitted pair is the caller's input, and the instance is
	// still perfectly able to serve — the refusal is about the document,
	// not about the instance.
	CodeServerCertReplace: {Code: CodeServerCertReplace, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"detail"}},

	CodeValidation: {Code: CodeValidation, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"file", "path", "constraint"}},

	CodeBadReference:        {Code: CodeBadReference, Class: ClassOperational, HTTPStatus: http.StatusBadRequest, Params: []string{"reference"}},
	CodeRegistryUnreachable: {Code: CodeRegistryUnreachable, Class: ClassOperational, HTTPStatus: http.StatusBadGateway, Params: []string{"host"}},
	CodeRegistryAuth:        {Code: CodeRegistryAuth, Class: ClassOperational, HTTPStatus: http.StatusBadGateway, Params: []string{"host"}},
	CodeInspectTimeout:      {Code: CodeInspectTimeout, Class: ClassOperational, HTTPStatus: http.StatusGatewayTimeout, Params: []string{"host", "timeout"}},
	CodeRefNotFound:         {Code: CodeRefNotFound, Class: ClassOperational, HTTPStatus: http.StatusBadGateway, Params: []string{"reference"}},

	CodeNotAllowlisted: {Code: CodeNotAllowlisted, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"host"}},
	CodeRecipeManaged:  {Code: CodeRecipeManaged, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"repository", "recipes"}},
	CodeSeedContent:    {Code: CodeSeedContent, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"repository"}},
	CodeTagImmutable:   {Code: CodeTagImmutable, Class: ClassPolicy, HTTPStatus: http.StatusConflict, Params: []string{"reference", "published", "candidate"}},

	CodeRangeUnusable: {Code: CodeRangeUnusable, Class: ClassOperational, HTTPStatus: http.StatusBadGateway, Params: []string{"reference", "detail"}},

	CodeVersionResolve: {Code: CodeVersionResolve, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"reference", "constraint", "detail"}},

	// 422 like CodeVersionResolve, and for the same reason: the request is
	// well formed and permitted, the recipe simply names something the
	// source does not publish.
	CodePlatformMissing: {Code: CodePlatformMissing, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"reference", "platforms", "available"}},

	CodeSignature:      {Code: CodeSignature, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"recipe", "fingerprints", "scope", "reserved", "reservedto"}},
	CodeDigestMismatch: {Code: CodeDigestMismatch, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"reference", "expected", "actual"}},
	CodeArtifactType:   {Code: CodeArtifactType, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"reference", "expected", "actual"}},

	CodeDestinationLimit: {Code: CodeDestinationLimit, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"reference", "limit"}},

	CodeChartDependency: {Code: CodeChartDependency, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"chart", "dependency"}},

	// 422 for both packing refusals: the instance is perfectly able to
	// serve — what it refuses is the tree it was pointed at.
	CodePackInput:      {Code: CodePackInput, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"detail"}},
	CodePackUnsafe:     {Code: CodePackUnsafe, Class: ClassPolicy, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"detail"}},
	CodePackNotAllowed: {Code: CodePackNotAllowed, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"path"}},

	CodeStoreRead:   {Code: CodeStoreRead, Class: ClassOperational, HTTPStatus: http.StatusInternalServerError, Params: []string{"detail"}},
	CodeStoreWrite:  {Code: CodeStoreWrite, Class: ClassOperational, HTTPStatus: http.StatusInternalServerError, Params: []string{"detail"}},
	CodeResumeSpool: {Code: CodeResumeSpool, Class: ClassOperational, HTTPStatus: http.StatusInternalServerError, Params: []string{"path", "detail"}},
	// 507: the request is well-formed and permitted — the target simply
	// cannot hold the result. RFC 4918's Insufficient Storage is the one
	// status that says that, and it keeps the pre-flight refusal apart
	// from the 500 of a store that broke.
	CodeInsufficientSpace: {Code: CodeInsufficientSpace, Class: ClassOperational, HTTPStatus: http.StatusInsufficientStorage, Params: []string{"path", "needed", "available", "shortfall", "margin", "free"}},
	CodeFileTooLarge:      {Code: CodeFileTooLarge, Class: ClassOperational, HTTPStatus: http.StatusInsufficientStorage, Params: []string{"path", "filesystem", "limit", "size", "what"}},

	// Removable-media transport (FR-054). The two overridable blocks are
	// policy refusals — an operator plugged in the wrong or the older
	// medium, and an admin may say otherwise (FR-094); everything else is
	// a verification verdict, which no override reopens.
	CodeMediaManifestMissing:    {Code: CodeMediaManifestMissing, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path"}},
	CodeMediaManifestUnreadable: {Code: CodeMediaManifestUnreadable, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "detail"}},
	CodeMediaFormatUnsupported:  {Code: CodeMediaFormatUnsupported, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"found", "supported"}},
	CodeMediaStoreFormat:        {Code: CodeMediaStoreFormat, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"found", "supported"}},
	CodeMediaGraphAltered:       {Code: CodeMediaGraphAltered, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "expected", "actual"}},
	CodeMediaZoneMismatch:       {Code: CodeMediaZoneMismatch, Class: ClassPolicy, HTTPStatus: http.StatusConflict, Params: []string{"expected", "found"}},
	CodeMediaStale:              {Code: CodeMediaStale, Class: ClassPolicy, HTTPStatus: http.StatusConflict, Params: []string{"zone", "resolved", "recorded", "media"}},

	CodeMediaFileMissing:         {Code: CodeMediaFileMissing, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "recipe"}},
	CodeMediaFileSize:            {Code: CodeMediaFileSize, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "expected", "actual"}},
	CodeMediaFileDigest:          {Code: CodeMediaFileDigest, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "expected", "actual"}},
	CodeMediaFileUninventoried:   {Code: CodeMediaFileUninventoried, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "recipe"}},
	CodeMediaContentUnreadable:   {Code: CodeMediaContentUnreadable, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "detail"}},
	CodeMediaContentAddress:      {Code: CodeMediaContentAddress, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "expected", "actual"}},
	CodeMediaIngredientsDisagree: {Code: CodeMediaIngredientsDisagree, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"recipe", "detail"}},

	CodeMediaUncovered:       {Code: CodeMediaUncovered, Class: ClassOperational, Params: []string{"path"}},
	CodeMediaUnreachable:     {Code: CodeMediaUnreachable, Class: ClassOperational, Params: []string{"path"}},
	CodeMediaMetadataAltered: {Code: CodeMediaMetadataAltered, Class: ClassOperational, Params: []string{"path"}},
	CodeMediaFileSetCache:    {Code: CodeMediaFileSetCache, Class: ClassOperational, Params: []string{"path", "files", "bytes"}},

	// 403 on both closed-gate codes, and deliberately not 404 or a bare
	// 503: the content exists and the instance is alive — it is refusing,
	// and a refusal an operator can read is the difference between
	// clicking Verify and calling support. ClassPolicy, because that is
	// what a secure-by-default refusal is (FR-075); the verification
	// verdicts themselves keep ClassVerification above.
	CodeMediaUnverified: {Code: CodeMediaUnverified, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"surface", "media", "screen"}},
	// 409: the medium is busy being verified, and the answer is to wait
	// for the run already in flight.
	CodeMediaVerificationRunning: {Code: CodeMediaVerificationRunning, Class: ClassOperational, HTTPStatus: http.StatusConflict, Params: []string{"stage"}},
	CodeMediaNotCleared:          {Code: CodeMediaNotCleared, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"surface", "media", "verdict", "screen"}},
	CodeMediaOutsideVerified:     {Code: CodeMediaOutsideVerified, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"surface", "media", "path", "screen"}},
	CodeMediaNothingCleared:      {Code: CodeMediaNothingCleared, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"surface", "media", "screen"}},

	// 422: the request is well formed, the confirmation is simply not the
	// word the requirement asks for.
	CodeResetConfirmation: {Code: CodeResetConfirmation, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"phrase"}},

	CodeLayoutInvalid: {Code: CodeLayoutInvalid, Class: ClassOperational, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "detail"}},
	CodeLayoutUnsafe:  {Code: CodeLayoutUnsafe, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "entry", "reason"}},
	CodeLayoutTarget:  {Code: CodeLayoutTarget, Class: ClassOperational, HTTPStatus: http.StatusConflict, Params: []string{"path"}},

	// Milestone 6 — scanning (6.1, R-13) and store integrity (R-31). The
	// non-blocking notes carry no status: they are never a response body.
	CodeScannerUnavailable:         {Code: CodeScannerUnavailable, Class: ClassOperational, Params: []string{"detail"}},
	CodeScannerUnverified:          {Code: CodeScannerUnverified, Class: ClassVerification, Params: []string{"path", "expected", "actual"}},
	CodeScanDBMissing:              {Code: CodeScanDBMissing, Class: ClassOperational, Params: []string{"repository"}},
	CodeScanDBStale:                {Code: CodeScanDBStale, Class: ClassPolicy, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"age", "max"}},
	CodeScanPolicyBlocked:          {Code: CodeScanPolicyBlocked, Class: ClassPolicy, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"reference", "violations", "threshold", "level"}},
	CodeScanPolicyAdvisory:         {Code: CodeScanPolicyAdvisory, Class: ClassOperational, Params: []string{"reference", "violations", "threshold", "level"}},
	CodeScanFailed:                 {Code: CodeScanFailed, Class: ClassOperational, Params: []string{"reference", "detail"}},
	CodeScanDBFuture:               {Code: CodeScanDBFuture, Class: ClassPolicy, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"built_at", "now"}},
	CodeScanDBRefused:              {Code: CodeScanDBRefused, Class: ClassOperational, Params: []string{"repository", "recipe", "scope"}},
	CodeScanRecipeThresholdIgnored: {Code: CodeScanRecipeThresholdIgnored, Class: ClassOperational, Params: []string{"recipe", "annotation", "threshold"}},
	CodeScanExceptionExpired:       {Code: CodeScanExceptionExpired, Class: ClassOperational, Params: []string{"id", "expires", "level"}},
	CodeScanUnscored:               {Code: CodeScanUnscored, Class: ClassOperational, Params: []string{"reference", "ids"}},
	CodeScanDetectedImage:          {Code: CodeScanDetectedImage, Class: ClassOperational, Params: []string{"reference", "declared", "evidence"}},
	CodeScanOutOfScope:             {Code: CodeScanOutOfScope, Class: ClassOperational, Params: []string{"reference", "declared"}},
	CodeScanSystemAdvisory:         {Code: CodeScanSystemAdvisory, Class: ClassOperational, Params: []string{"reference", "recipe"}},

	CodeIntegrityBlobDigest: {Code: CodeIntegrityBlobDigest, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "expected", "actual"}},
	CodeIntegrityIncomplete: {Code: CodeIntegrityIncomplete, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"reference", "missing"}},
	CodeIntegrityOrphan:     {Code: CodeIntegrityOrphan, Class: ClassOperational, Params: []string{"path"}},
	CodeIntegrityRunning:    {Code: CodeIntegrityRunning, Class: ClassOperational, HTTPStatus: http.StatusConflict, Params: []string{"task"}},
	CodeIntegrityCancelled:  {Code: CodeIntegrityCancelled, Class: ClassOperational, Params: []string{"task"}},
	CodeIntegrityUnreadable: {Code: CodeIntegrityUnreadable, Class: ClassVerification, HTTPStatus: http.StatusUnprocessableEntity, Params: []string{"path", "detail"}},

	// Milestone 7 (see the declarations; TBY-SCN-026..028 are emitted
	// since R-15). Startup refusals and non-blocking notes carry no
	// status: they are never a response body.
	CodeUnitImportDisabled:      {Code: CodeUnitImportDisabled, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"setting"}},
	CodeRegistryPushDisabled:    {Code: CodeRegistryPushDisabled, Class: ClassPolicy, HTTPStatus: http.StatusForbidden, Params: []string{"setting"}},
	CodeScanExceptionOutOfScope: {Code: CodeScanExceptionOutOfScope, Class: ClassOperational, Params: []string{"id", "reference", "scope"}},
	CodeScanVEXInvalid:          {Code: CodeScanVEXInvalid, Class: ClassOperational, Params: []string{"path", "detail"}},
	CodeScanExceptionUnbounded:  {Code: CodeScanExceptionUnbounded, Class: ClassOperational, Params: []string{"id"}},
	// 409: the request is well formed; this instance's configuration is
	// what cannot answer it.
	CodeAidsNoRegistry:       {Code: CodeAidsNoRegistry, Class: ClassOperational, HTTPStatus: http.StatusConflict},
	CodeDiagnosticsFailed:    {Code: CodeDiagnosticsFailed, Class: ClassOperational, HTTPStatus: http.StatusInternalServerError, Params: []string{"detail"}},
	CodeDiagnosticsRedaction: {Code: CodeDiagnosticsRedaction, Class: ClassPolicy, HTTPStatus: http.StatusInternalServerError, Params: []string{"member"}},
	CodeDiagnosticsBusy:      {Code: CodeDiagnosticsBusy, Class: ClassOperational, HTTPStatus: http.StatusConflict},
	CodeClockBeforeBuild:     {Code: CodeClockBeforeBuild, Class: ClassOperational, Params: []string{"now", "anchor", "gap"}},
	CodeClockBeforeMedium:    {Code: CodeClockBeforeMedium, Class: ClassOperational, Params: []string{"now", "anchor", "gap", "medium"}},
	CodeStateLayoutUnknown:   {Code: CodeStateLayoutUnknown, Class: ClassOperational, Params: []string{"root", "version"}},
	CodeStatePermissions:     {Code: CodeStatePermissions, Class: ClassPolicy, Params: []string{"path", "mode"}},
	CodeStateIdentityMissing: {Code: CodeStateIdentityMissing, Class: ClassOperational, Params: []string{"entry"}},

	CodeTaskNotFound: {Code: CodeTaskNotFound, Class: ClassOperational, HTTPStatus: http.StatusNotFound, Params: []string{"id"}},

	CodeInternal:    {Code: CodeInternal, Class: ClassOperational, HTTPStatus: http.StatusInternalServerError},
	CodeNotFound:    {Code: CodeNotFound, Class: ClassOperational, HTTPStatus: http.StatusNotFound},
	CodeUnreachable: {Code: CodeUnreachable, Class: ClassOperational},

	CodeRequestTooLarge:      {Code: CodeRequestTooLarge, Class: ClassOperational, HTTPStatus: http.StatusRequestEntityTooLarge, Params: []string{"limit"}},
	CodeUnsupportedMediaType: {Code: CodeUnsupportedMediaType, Class: ClassOperational, HTTPStatus: http.StatusUnsupportedMediaType, Params: []string{"type", "want"}},
}
