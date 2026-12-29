# Plan — Legacy UNKNOWN reconciliation fallback (sent-mail evidence)

Status: PLAN ONLY. No implementation until Owner/architect approval.

## Root cause (proven)

- Legacy send (2026-12-29 03:24 UTC) set wire Message-ID
  `<act_prop_5c3eac5ea2332e21@chase.local>` (pre-E1 caller).
- The sent copy exists in the sender mailbox (Owner-confirmed),
  but Gmail rewrote its Message-ID to
  `CAKcSoxz+c64QsoGsapx8qN_DxX81UxZ34i1KiR2NuSDC7vsPXA@mail.gmail.com`.
- Sweep Phase 3 correctly fences the workflow every 30s, then
  searches `rfc822msgid:act_prop_…@chase.local` — zero hits forever.
  Action stays UNKNOWN; UI withholds Start review by design
  (`gmail_outcome_unknown` duplicate-send guard). No blind resend
  has occurred (single attempt row).

## Fix — fallback sent-mail evidence in the legacy reconciler

In `sweepLegacyUnknown`, after the existing Message-ID search
returns not-found, fall back to a verified sent-mail search:

1. Query: `in:sent to:<proposal recipient> subject:"<proposal subject>"`
   via the same read-only `LegacyGmailReconciler` transport/auth.
2. For candidates (require exactly one body-verified match):
   fetch the full message; verify To header == recorded recipient,
   Subject == recorded subject, and the text/plain body equals the
   recorded proposal body (CRLF/trailing-whitespace normalized).
   Body equality is the evidence — subject/recipient alone never
   finalizes.
3. Exactly one verified match → finalize APPLIED through the
   existing `RecordEmailResult` receipt transaction with
   `Reconciled: true`, provider `gmail`, Gmail message/thread IDs
   from the search result. Log `sweep legacy reconciled via sent search`.
4. Zero verified matches → stay UNKNOWN (later sweeps retry).
   Multiple verified matches → ambiguous, stay UNKNOWN, log warn.
5. Message-ID search retained first for rows whose RFC Message-ID
   Gmail actually preserved; also bracket the query value
   (`rfc822msgid:<id>`) while touching it.

Fail-closed properties preserved: read-only Gmail access, no new
send, no manual DB writes, UNKNOWN stands on any ambiguity.

## Tests

- Reconciler unit (fake transport): bracketed query asserted;
  sent-search returns the unique body-matching candidate;
  subject-match/body-mismatch → not found; two body matches →
  ambiguous error; zero candidates → not found.
- Sweep integration (existing host sweep harness): legacy UNKNOWN
  action with Gmail-rewritten Message-ID finalizes to applied via
  fallback; attempt/action rows updated; workflow already fenced.
- Existing sweep/reconcile tests remain green.

## Release path

- Implement + focused tests (host/providers) + race/vet/gitleaks.
  (Full PG18 suite only if host behavior beyond the sweep changes;
  sweep tests run under the PG harness when invoked.)
- Commit/push. New digest (code changed; ops migrate/secrets/deploy
  unchanged in scope) → architect signature review → Owner sign →
  preflight (fresh inventory) → migrate (no-op at v9) → secrets →
  deploy → verify → observe sweep finalizing the UNKNOWN within
  ~1 minute → dashboard shows Completed + Start review →
  Owner manual acceptance on the new cycle (Resend Approve & Send).
