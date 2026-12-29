# Release Execution Plan — EmailDelivery RC deploy (formerly prompt10)

This document is the execution plan bound into the deployment
digest by `deploymentBindings` (paired with
`prompt10_evidence_manifest.json`; the builder verifies the
manifest's `execution_plan_sha256` against this file). It describes
the current release only. Source identity (commit/tree) is bound
separately from git at plan generation — intentionally not embedded
here, so this file can never go stale against itself.

## Release scope

Combined RC: prompt18 evidence resilience, prompt19 stale
classification + worker diagnostics + canary gate, V1 dashboard
recurring-cycle derivation, E1 sender-bound approval v2,
E2 EmailDelivery capability (Resend adapter in the Notification
Worker, local adapter; `option-a` Gmail customer sends removed),
E3 threading ingest, E4 sweep finalize/reconcile/fencing, RC
corrections C1–C3 (fail-closed retention with pre-dispatch anchor,
cancel-before-recover sweep, worker adapter-version check) plus
the C2 RLS exec-ref resolution fix.

Signed operations for this release: `migrate`, `secrets`, `deploy`
only. `provision` and `seed` are deliberately out of scope and
fail closed under this plan. `verify` is read-only.

## Migrations

`000001`–`000009`, of which this release adds:

- `000008_delivery_binding`: approval threading headers,
  `chase_external_actions.rfc822_message_id`,
  `chase_gmail_messages.rfc822_message_id`.
- `000009_attempt_initiated`: `initiated` outcome for durable
  pre-dispatch retention anchors.

## Targets

- Core: Fly app `chase-core`
- Sprites: `chase-agent`, `chase-provider-worker`,
  `chase-notification-worker`, `chase-inference-worker`
- Database: Neon project/branch in the evidence manifest

## Sender configuration (bound in plan PublicConfig)

Live mode is `resend` (builder rejects any other live mode for
this release). `CHASE_DELIVERY_FROM` and `RESEND_FROM` must both
be present and equal; exact values are bound into the signed plan
and shown on the Owner approval page. Secret values are never in
the plan or page.

## Rollback preflight — MANDATORY before the first mutation

No mutating operation runs until all of the following are verified
(read-only) and recorded in the write-ahead journal
(`write-ahead-changed-set-v1`):

1. Actual target inventory: current Core machine IDs and previous
   images; each Sprite instance ID and previous binary hash;
   Neon project/branch identity.
2. Verified backups/checkpoints: a restore point for the Neon
   branch captured and confirmed readable before migration.
3. Durable write-ahead journal initialized for this deployment
   (changed-set recorded before each mutation step).

Any incomplete inventory, unverified backup, or unwritten journal
entry **stops execution**. Previous-image/binary identities are
captured at execution time by this preflight — never copied from
stale committed evidence.

## Execution sequence (post-signature only)

1. Preflight above.
2. `migrate` (000008, 000009).
3. `secrets` (mode flip already staged in live.env; Core gains
   `CHASE_DELIVERY_FROM`; worker env unchanged).
4. `deploy` (Core Machine + four Sprites from the digest-bound
   source tree).
5. `verify` (health + synthetic BoxVerify canary gate).
6. Step 0 reconciliation observed: sweep fences the stuck v1
   workflow unconditionally, then `rfc822msgid:`-searches the
   legacy UNKNOWN send. APPLIED required before any recording;
   UNKNOWN stands (no blind resend) if not found.

## Rollback

`write-ahead-changed-set-v1`: each mutation records its prior
identity in the journal before applying; rollback restores prior
images/binaries and secrets staging from that journal. Migration
000009 down is forward-only in practice (fails while `initiated`
rows exist; never rewrite attempt history).
