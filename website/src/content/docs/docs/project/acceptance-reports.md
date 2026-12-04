---
title: Acceptance reports
description: The raw crucible reports of every delivered milestone, unedited, and the defects the net caught before publication.
sidebar:
  order: 3
---

Every milestone's definition of done includes a raw acceptance report:
the crucible scenario replayed on a real disposable node, published
unedited — every check listed, one line per claim, digests included. The
reports live in
[`docs/acceptance/`](https://github.com/tobby-fetch/tobby-fetch/tree/main/docs/acceptance)
in the repository. This page indexes them.

The five crucible reports in the repository are the output of a **full
replay of every milestone**, run on 2026-08-27 for the v0.5.0 acceptance
(commit `51112c3`), on a disposable bare-metal host created and destroyed
in the same session — every milestone was replayed rather than reasoned
about, which is what makes the cascade a property and not a memory. The
milestone-1 to milestone-4 files are that run reproducing them; the
previous full replay was 2026-08-22, for the v0.4.2 re-acceptance. The
latest full replay is 2026-11-07, for the v0.5.1 maintenance release: the
same 88 checks after the move to Go 1.27 and every dependency's latest
release, in one report. The latest is 2026-11-12, for v0.6.0: milestones 1
to 5 again (the same 88 checks) and the six milestone-6 scenarios (81
checks), on commit `4d8ad1b`. The latest of all is 2026-11-23, for
v0.7.0: milestones 1 to 6 again and the eleven milestone-7
scenarios, crown included. Since then, 2026-12-04 for the v0.7.1
maintenance release: milestones 1 to 7 replayed in full, in one report.


## The reports

### [milestone-1-crucible-report.txt](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-1-crucible-report.txt) — foundations

Connected node and air-gapped node on the Incus crucible, a loop-backed
block device as the medium. Checks: embedded-registry round-trip under a
relocated name, egress canary failing as required (the air gap proven by
construction), and the media round-trip — a store filled in the connected
zone, physically re-attached, serving digest-identical content across the
gap. All checks pass.

### [milestone-2-crucible-report.txt](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-2-crucible-report.txt) — secure user journey

Source registry plus a secure node. Checks: the refusal to start without
an account (exit 3, `TBY-AUTH-001`), anonymous rejected on the API
(RFC 9457) and the registry (Basic challenge), an import driven entirely
through `/api/v1` with the pinned digest preserved, a standard third-party
client pulling with credentials, and a task surviving a SIGKILL restart
with zero re-transfer. All checks pass.

### [milestone-2-topology-report.txt](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-2-topology-report.txt) — hermetic tier

The same journey on the hermetic CI topology (2026-08-12, developer
workstation), including idempotence: the second import moved zero bytes.
Its trailer documents the two-tier split — this containerized scenario
gates merges, the crucible run above gates the milestone.

### [milestone-3-crucible-report.txt](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-3-crucible-report.txt) — recipe engine

Real cosign key pairs generated on the node. Checks: a signed recipe
synchronized with pinned digests intact and a sparse index copied as such,
a foreign-signed recipe refused (`TBY-SIG-001`) with nothing landed, zero
bytes on the second synchronization, **both** cosign signature layouts
verifying (the Sigstore bundle of cosign 3.x and the classic tag), FileSet
serving with range requests and traversal refused, and a two-hop cascade
with the recipe unmodified. All checks pass.

### [milestone-4-crucible-report.txt](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-4-crucible-report.txt) — passthrough

The instance deployed from the reference Helm chart, a private PKI issued
by the scenario, an authenticated forward proxy built from the repository.
Checks: secure-by-default posture and its banner-carrying override, a full
promotion cycle with signatures re-verified before push, an idempotent
second cycle, the runtime interval change audited and surviving restart,
an off-list destination refused before any byte moved — and the same
promotion from a sealed node whose only route is the authenticated proxy,
over private-PKI TLS. All checks pass.

### [milestone-5-crucible-report.txt](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-5-crucible-report.txt) — mirror and air-gap

The whole physical transfer, on a real detachable block device across a
network gap that has no route rather than an unused one. Thirty-two checks:
an undersized medium refused before any transfer with the shortfall in
bytes and nothing written, a real FAT32 volume identified with its 4 GiB
per-file ceiling, no synchronization firing on its own in mirror mode, a
plan run leaving the store byte-identical, the prune running *before* the
manifest so the inventory describes what the medium finally holds, a
credentials file planted under the store stopping the instance dead — then
the trip. On the far side: nothing served before verification, a medium
addressed to another zone refused and its administrator waiver recorded,
and the arbitration this milestone exists for — one delivery blocked whole
and named with the file that failed, its intact neighbour pushed. Then the
cleared delivery pulled back inside the isolated zone by a standard OCI
client, the return log on the medium outside the manifest's coverage, a
medium rewound in time refused with both timestamps named, `skopeo` reading
the exported layout, the guides answering offline in both languages, a
directory packed inside the zone served under `/files/` with no write
method accepted, and a reset refused without its typed confirmation. All
checks pass.

One product defect was found here and nowhere else: `tobby sync` could not
trigger a serving instance, because it read the API's task envelope as a
bare task. Its own test suite was green — the fake instance in it answered
what the client expected instead of what the API sends.

### [release-0.5.1-crucible-report.txt](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/release-0.5.1-crucible-report.txt) — maintenance re-acceptance

Milestones 1 to 5 replayed end to end for v0.5.1 — a release that changes
the toolchain and every dependency rather than a feature, which is exactly
when a cascade is worth replaying instead of trusting. The five scenario
reports are concatenated unedited, 88 checks, all passing. The run also
caught a regression the release itself had introduced: the m4 scenario
read the test proxy's log in a form the release had just changed, which
the hermetic CI tier would have failed on too. Its trailer records the
two staging defects the new guest image exposed, fixed before the run.

### Milestone 6 — hardened controls and enterprise identity

Run 2026-11-12 on commit `4d8ad1b`, on a disposable bare-metal host
created and destroyed in the same session. Milestones 1 to 5 replayed
first, 88 checks, one report each
([m1](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-regression-m1-crucible-report.txt),
[m2](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-regression-m2-crucible-report.txt),
[m3](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-regression-m3-crucible-report.txt),
[m4](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-regression-m4-crucible-report.txt),
[m5](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-regression-m5-crucible-report.txt)).
Then six scenarios, 81 checks:

- [a-scanning](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-crucible-report-a-scanning.txt):
  the pinned Trivy binary delivered through the `tobby-system` channel,
  advisory and blocking policies, the database crossing the air gap, and a
  scanner binary tampered on disk never executed — repaired from the
  verified delivery and audited (`scan.scanner.repaired`), or refused.
- [a-self-update](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-crucible-report-a-self-update.txt):
  Tobby carrying its own next release across the gap, the version signed
  by the site key pushable and the one signed only by the project key
  blocked.
- [b-auth](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-crucible-report-b-auth.txt):
  OIDC and SAML against a real Keycloak, roles from groups, the local
  account still usable with the identity provider unreachable.
- [c-assurance](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-crucible-report-c-assurance.txt),
  [c-integrity](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-crucible-report-c-integrity.txt),
  [c-trust-scopes](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-crucible-report-c-trust-scopes.txt):
  reduced-assurance markers carried to the destination and the transfer
  slip, the store integrity check, trust scopes on both sides of the gap.

All checks pass — with one disclosure. The a-scanning scenario was fixed
on the node during the run: two of its probes fetched a manifest without
an `Accept` header, which an OCI registry answers with 404, so the
"advisory push landed" check failed although the image was there, and the
"blocked image absent" check passed vacuously. The probes now send the OCI
media type; the product was not changed. The first, failing run is
published beside the passing one
([a-scanning-first-run-FAILED](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-6-crucible-report-a-scanning-first-run-FAILED.txt)).

An earlier run the same day, on commit `0bc893e`, failed three of the six
scenarios and found two product defects nothing else had: a recipe
admitted by an `allowUnsigned` scope refused at push when its cookbook host
carries a port (B-055), and no chart published by `helm push` able to be
synchronized, because helm omits a field the test fixtures always wrote
(B-056). Both are fixed in v0.6.0, each with a test that failed before.

### Milestone 7 — finishing, documentation and acceptance (v0.7.0)

Run 2026-11-23 on disposable bare-metal hosts, each created and destroyed
in the same session. Milestones 1 to 6 replayed first on commit `c8d1b13`,
175 checks, one report each
([m1](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m1-crucible-report.txt),
[m2](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m2-crucible-report.txt),
[m3](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m3-crucible-report.txt),
[m4](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m4-crucible-report.txt),
[m5](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m5-crucible-report.txt),
and the six milestone-6 scenarios: [a-scanning](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m6-crucible-report-a-scanning.txt), [a-self-update](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m6-crucible-report-a-self-update.txt), [b-auth](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m6-crucible-report-b-auth.txt), [c-assurance](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m6-crucible-report-c-assurance.txt), [c-integrity](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m6-crucible-report-c-integrity.txt), [c-trust-scopes](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-regression-m6-crucible-report-c-trust-scopes.txt)).
Then the eleven milestone-7 scenarios on commit `e9ea100`, 200 checks:

- [a-consumption-aids](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-a-consumption-aids.txt): the mapping table and the generated
  `registries.yaml`, the same from the API and the command line, byte for
  byte, and the rewrite rules reaching every pinned digest.
- [b-clock](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-b-clock.txt), [b-diagnostics](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-b-diagnostics.txt), [b-rebuild](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-b-rebuild.txt),
  [b-supervision](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-b-supervision.txt): an implausible clock reported and nothing
  corrected, a diagnostic bundle that leaks none of the planted secrets,
  an instance rebuilt on a fresh node from its state directory, and the
  alert rules and dashboard tested against a real Prometheus.
- [c-emergency-path](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-c-emergency-path.txt), [c-exceptions](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-c-exceptions.txt), [c-provenance](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-c-provenance.txt):
  the emergency procedure followed literally from its page, scoped and
  bounded exceptions that re-block visibly when they expire, and the
  provenance of every repository.
- [d-hardening](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-d-hardening.txt): the hardening switches against real Docker, Podman,
  Helm, ORAS and skopeo clients, CSRF and the security headers.
- [e-docs-offline](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-e-docs-offline.txt): the bilingual documentation served by an
  instance inside the air-gapped zone, every page, link and error code.
- [z-crown-rke2](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-7-crucible-report-z-crown-rke2.txt): the crown — an RKE2 cluster installed on a bare
  Rocky Linux 9 node, SELinux enforcing, from nothing but what Tobby
  carried across the gap, with zero packets leaving the isolated zone.

All checks pass — with one disclosure. On the first node of the day, the
two scenarios that start a virtual machine (b-clock and the crown) failed:
the VM did not start. The QEMU log the scenarios print named the cause —
that rented host's processor addresses 36 bits of physical memory, too few
for the virtual machines — and the eleven milestone-7 scenarios were
replayed on a second host, whose reports are the ones published here.
The first full milestone-7 run also exposed scenario defects only — a VM
image needing Secure Boot off, a distribution package that does not
exist, a digest variable overwritten, an RPM repository emptied by `dnf`
— fixed in the scenarios; the product was not changed for them. The two
adversarial reviews of the milestone, before this acceptance, found and
fixed nine product defects (B-063 to B-071).

### [release-0.7.1-crucible-report.txt](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/release-0.7.1-crucible-report.txt) — maintenance re-acceptance

Milestones 1 to 7 replayed end to end for v0.7.1, on `main` at commit
`d7a9d01` once every fix of the release was merged, on a disposable
bare-metal host created and destroyed in the same session. The release
changes how the state root is opened, how the vulnerability database is
trusted and how upstream signatures are copied: paths every milestone
crosses, so the whole cascade was replayed rather than the scenarios
nearest the fixes. The 22 scenario reports are concatenated unedited,
375 checks, all passing, crown included: the RKE2 cluster built from bare
OS to Ready inside the isolated zone, with no packet leaving it. The
harness lost its SSH session after the crown had completed; the report it
fetched ends on the scenario's completion line, and the trailer says so.
The only product commits merged after the run move Unix-only code of the
secret-file package to its own file and add tests, with no change in
behaviour.

### [milestone-4-quality-audit.md](https://github.com/tobby-fetch/tobby-fetch/blob/main/docs/acceptance/milestone-4-quality-audit.md) — point-in-time audit

Run 2026-08-21 on v0.4.1, between milestone 4 and milestone 5: eight
review dimensions plus tooling, then an adversarial round where every
high-severity finding was handed to an independent reviewer instructed to
refute it. Four confirmed high-severity findings (two concurrency defects,
unbounded task history, a spec-side digest defect), each proven by
execution; all fixed in v0.4.2, the remainder explicitly deferred with
owners. The findings are published with the same candor as the green
reports.

## B-014 and B-015 — proof the net catches

The point of a two-tier proof system is what it finds. The milestone-4
header of the roadmap records it plainly: **two defects were found by the
crucible and corrected before publication.**

- **B-014** — trust scopes were matched against two different pattern
  spaces on the two halves of a promotion. On any registry carrying a
  port, a correctly written scope admitted a recipe at import, then
  refused it before the push with `TBY-SIG-001`. Invisible to unit tests:
  the two code paths were each tested separately, and without a port.
  Found by replaying the milestone-4 crucible scenario.
- **B-015** — a Sigstore-bundle signature (cosign 3.x's default) verified
  on the zone that fetched it and was gone one hop down: the verifier had
  learned both layouts at milestone 3, the *copy* path had only learned
  the old one, so a downstream zone refused content its upstream had
  accepted. Found by replaying the milestone-*3* crucible scenario during
  milestone-4 acceptance — the reason every delivered scenario stays
  runnable forever.

Neither defect was observable below the crucible tier: both needed real
registries, real signatures and a real multi-hop topology. Both fixes
shipped in v0.4.0 with regression tests that were first run against the
unfixed code, and the changelog names them with their root causes.

How the scenarios and reports are built is on
[tests and proofs](../tests-and-proofs/); how each release train relates
to a milestone is on [releases and compatibility](../release-compatibility/).
