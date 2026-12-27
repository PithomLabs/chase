# CHASE instruction discovery record

Date: 2026-12-27  
Repository: `/home/chaschel/Documents/go/chase`  
Module: `github.com/pithomlabs/chase`

## CHASE repository instructions

- No `AGENTS.md` or `AGENTS*.md` files exist in `/home/chaschel/Documents/go/chase`.
- `plans/` contains the governing CHASE planning documents only. `plans/prompt3_min2_review.md` is the latest cumulative review and supersedes earlier conflicting statements in `plans/prompt3_min2.md`.

## Miniapp Studio instruction files read (v0.2.12 checkout)

The external framework checkout is `/home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11` (the directory name is historical; its branch is the v0.2.12 release tree).

| File | Scope | Material restrictions retained |
|---|---|---|
| `AGENTS.md` | Studio operating entry point | K1–K8 invariants; Role 2a/2b authority separation; forced RLS; no agent self-approval; F1 open; G-01 closed in v0.2.12 but declarative MiniappSpec gate remains; domain-agnostic core; Taskfile-first; evidence honesty; no secrets in code/logs |
| `AGENTS_ZERO_CLI.md` | Agent/human work division | Agent performs investigation/implementation/tests; human only for credentials, approvals, external configuration; never print secrets; report skips/blocks honestly |
| `AGENTS_GUIDELINES.md` | Engineering contract | Root-cause fixes; evidence classes; threat/permission model; concurrency/durable state; PG18-only local database gate; no test weakening; no framework expansion without approval |
| `AGENTS_FRAMEWORK.md` | Framework governance | API v3 contracts; public contract/versioning rules; Taskfile-first; no provider integrations in core; no framework modifications for CHASE |
| `AGENTS_PROTOCOL.md` | Agent delivery protocol | Immutable artifacts; environment separation; server-side authorization; cross-tenant denial; unknown outcomes never blindly retried |
| `AGENTS_DEVT.md` | Development/push governance | Local commits allowed; external push/merge/release remain owner-controlled; preserve existing worktree state |
| `AGENTS_CONTAINER.md` | Local container ownership | Unique managed container names, canonical labels, digest-pinned PG18 image, cleanup via trap, no foreign container removal |
| `AGENTS_TODO.md` | Tracker/evidence workflow | Evidence commands include command, exit status, target identity; never mark a skipped/unrun test as PASS |

## CHASE governing decisions applied

- `plans/prompt3_min2.md` defines the January 1 CHASE demo scope.
- `plans/prompt3_min2_review.md` is cumulative and authoritative where later sections correct earlier text:
  - Gate B correction: CHASE is a Go-native API v3 Miniapp; declarative MiniappSpec v1 stays read-only and does not block CHASE. Do not modify Miniapp Studio.
  - Role 2a (Personal Agent) proposes only; Role 2b (CHASE Core) owns authority, validation, state, and execution.
  - Provider, Notification, and Inference Workers are constrained infrastructure, not additional Miniapp roles or business authorities.
  - Role 2a dispatch is a Sprite-initiated bounded long-poll (≈30s, immediate reconnect, backoff cap ≈5s, always-on Sprite).
  - Gmail proof deadline is **December 28, 2026 end of day Asia/Manila** (both retrieval and approved send); on failure, the Owner chooses between the temporary bounded Core-owned Gmail transport exception and the reduced no-send demo.
  - Jan 1 corpus is one provider-backed golden scenario plus four adversarial cases; blind evaluation is post-January 1.
  - Dashboard is one Core-served screen with four states and six specific Blocked reasons.
  - Taskfile-first governs repeatable/mutating/evidence operations; diagnostic reads and ordinary Git operations are exempt.

## Conflicts resolved

1. Earlier `prompt3_min2.md` said implementation was blocked until both G-01 and a separate write-policy gate closed. The later review's Gate B correction is authoritative: use Go API v3 Command/Job/Flow/Effect and leave MiniappSpec v1 read-only. No Miniapp Studio files were modified.
2. Earlier corpus text described a large blind evaluation corpus; the later Critical-Path Amendment §8 limits January 1 to the golden scenario plus four adversarial cases and defers the blind corpus.
3. Earlier zero-CLI wording prohibited raw Go/Git commands universally; the later amendment §4 exempts diagnostic reads and ordinary Git operations while keeping Taskfile-first for repeatable operations.

## Framework API observations affecting implementation

- Published t1 v0.2.12 contains a test-only import of the retired `github.com/PithomLabs/miniapp-studio/store` package; `go mod tidy -e` was required to resolve the module graph. Production build/test of CHASE does not use that stale test file. This is recorded as an upstream test-packaging limitation, not hidden.
- `sdk.Run` does not expose `Identity()`; CHASE Flow handlers rely on the tenant-scoped `Writer`/transaction context and trusted Core-created Flow input.
- `sdk.ReadCapability` does not carry fx credential minting or enforce operation `Uses`; CHASE's live Gmail read/send credential path therefore remains an explicit Phase 0 / Owner decision item and is reported BLOCKED/NOT RUN for live gates unless a supported mechanism is configured.
- `flowtranslate` supports `sdk.Wait` and `sdk.TxApprovalAs`, not `sdk.WaitAs`; CHASE uses `sdk.Wait` and typed JSON values.
