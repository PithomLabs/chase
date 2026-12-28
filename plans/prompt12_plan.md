# Prompt12 Plan — AGREED: P0 ONLY

Basis: `plans/prompt12.md` (architect code review at `0d68408`) and this
file's prior approved draft. Owner decisions recorded 2026-12-28:
identity = verified client-role Gmail connection; scope = P0 only;
terminal semantics = Core preflight + authenticated terminal reporting.
Architect clarifications folded in as decided below (fact-content
replacement, Core-side empty-draft handling, guarded persistence
everywhere).

Verified live facts (read-only): `mailbox_role=client` →
``, connected; `chase_clients.contact_email` =
`billing@acme.test` (outbound recipient, unchanged); bound messages
`From: Gani Mendoza <>`.

## Goal

Fix the correspondence-identity contract and terminal failure
semantics so the live demo golden path reaches the Owner approval
screen: Start review → Core correspondence preflight → evidence
search/verify → inference draft → proposal → *Needs your approval*.
No P1 work (replay instrumentation, transaction restructuring,
always-on workers) in this round.

## Success Criteria

- Dispute facts are derived by Core from messages whose parsed `From`
  matches the verified client-role sender; the stored proposal facts
  are exactly the Core-recomputed facts (text, message ID, thread).
- Zero eligible correspondence blocks terminally at
  `correspondence.preflight` (`client_correspondence_unmatched`)
  before any Pinecone/Box/inference call; the run cannot be reclaimed.
- Empty inference output terminates in Core at `proposal.drafting`
  (`agent_empty_draft`); permanent agent-side failures are reported
  through an authenticated endpoint. No silent second execution cycle.
- Every terminal persistence path is guarded: only a `claimed`/`running`
  run transitions, atomically with its blocked event; stale writers
  cannot overwrite a terminal run.
- Live acceptance arrangement passes: verified sender
  ``, `From: Gani Mendoza <>`,
  contact/recipient remains `billing@acme.test`, facts cite the Gani
  messages, approval screen reached. Approving/sending the payload is
  NOT part of deployment verification.

## Commit A — Identity, preflight, derived facts

1. Shared strict mailbox parser in `internal/app` (net/mail, exactly
   one address, lowercased bare addr; reject malformed/multi).
   Unit tests: display-name, bare, case/whitespace, malformed.
2. Identity resolution: `GetGmailConnectionByRole(client)` →
   `mailbox_email` is the sole authorized inbound sender identity.
   `Client.ContactEmail` remains the outbound recipient only.
3. `AgentContext`: after gmail-retrieving completed, run
   `correspondence.preflight` (new step const + JS label): compute
   eligible messages (case messages whose parsed From equals the
   verified sender), derive `DisputeFacts` (cap 4, list order) into new
   `AgentContextOutput.DisputeFacts`. Zero eligible or no client-role
   connection → `ErrClientCorrespondenceUnmatched` → handler persists
   terminal `client_correspondence_unmatched` (domain const/message +
   JS fallback), HTTP 422.
4. Agent `buildProposal` uses context facts verbatim (local
   `EqualFold(m.From, ContactEmail)` removed); empty facts →
   sentinel error (defense in depth).
5. `SubmitProposal`: recompute expected facts in its transaction
   (same helper) and **replace** the submitted fact list with the
   recomputed one before persisting — content, IDs, threads, order,
   cap, and duplicates are therefore Core-derived by construction.
   Recomputed-empty → `client_correspondence_unmatched` at
   `proposal.drafting`.
6. Fixtures: seed client-role connection (`mailbox_email` = scenario
   client sender) in the shared demo-seed/test helpers and benchmark
   loader path so strict identity holds in tests.

## Commit B — Terminal semantics, guarded persistence, alignment

7. `FailRunIfActive` store update (status-guarded, returns affected
   rows). Convert `persistRunFailure` to use it for **all** terminal
   paths (evidence, Gmail, governing, preflight, draft): transition +
   blocked event stay in one transaction; 0 rows → rollback and a
   structured warn log (persistence errors still logged, never silent).
8. Draft handler: explicit empty subject/body check before/alongside
   `ValidateInferenceResponse` → persist `agent_empty_draft` terminal
   at `proposal.drafting` (new domain code/message + JS fallback).
   Other inference-validation failures keep current mapping (narrow
   scope, per decision).
9. Agent terminal endpoint `POST /internal/agent/runs/fail`
   (run-scoped token, operation `agent.run.fail`): allowlisted codes
   only (`no_client_facts` → `client_correspondence_unmatched` at
   `correspondence.preflight`; `empty_draft` → `agent_empty_draft` at
   `proposal.drafting`, defense-in-depth), server-chosen step,
   `FailRunIfActive` + event atomically, 409 when no longer active.
   `buildProposal` sentinel errors are reported best-effort; transient
   transport errors keep re-poll behavior.
10. Classification alignment: `token_rejected`/`token_replay_rejected`
    are non-transient in `classifyEvidenceErr` (matching worker-client
    retryability).
11. Tests: parser units; PG preflight tests (display-name From +
    verified sender mismatch arrangements; zero-eligible → terminal
    unmatched, no `evidence.searching` event, poll does not reclaim);
    SubmitProposal tampered-fact replacement (stored facts equal
    recomputed); empty-draft terminal persistence; endpoint
    valid/409/stale-agent cases; deployed-arrangement golden variant
    (below). Full PG18 suite + race on touched packages.

## Acceptance gate (test)

- Verified `mailbox_role=client` sender ``;
  inbound `From: Gani Mendoza <>`; client contact
  `billing@acme.test`; proposal facts cite the Gani messages; approval
  recipient remains `billing@acme.test`; UI state `needs_approval`.
- Zero-eligible case blocks at `correspondence.preflight` with no
  Pinecone/Box/inference calls and no reclaim on next poll.

## Deployment round 6

1. Fresh plan digest bound to both commits → Owner signature (no live
   mutation before signature).
2. Checkpoints + journal write-ahead (existing discipline).
3. Migrate (no-op marker) → secrets → deploy → verify. Provision and
   seed skipped (resources/data unchanged; markers are digest-bound).
4. Running-version proof: both Core Machines on the new image; sprite
   process start times after deploy; on-disk vs executing hashes.
5. Warm-up probe: one real Pinecone query + Box verify through the
   provider worker.
6. Owner reloads dashboard, clicks Start review, verifies the actual
   approval screen. Actual payload approval/send remains the Owner's
   separate demo decision.

## Risks / Deferred

- Fixture seeding touchpoints may surface across test setups;
  mitigated by the shared seed helper + full-suite enumeration.
- Deferred to P1 (explicitly out of scope): replay-consume
  instrumentation and latency work, splitting provider/inference calls
  out of DB transactions, always-on provider worker. If replay
  unavailability blocks the demo after this round, its codes are now
  recorded and it becomes the next diagnosis.
- Rollback: checkpoints + previous-image journal; no schema migration
  in P0. Commit history preserved; HEAD advances from `f11999a` (+docs
  `0d68408`).
