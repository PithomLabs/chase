

APPROVED

**No remaining structural blockers.**



The revised plan resolves the previously identified issues:

- Atomic K6→K5 ownership transitions prevent stale workers from beginning or finalizing effects.
- Durable K6 send permits close the check-then-call race.
- Coordinated renewal and lease refresh prevent permit-held calls from falsely losing ownership.
- Memory and PostgreSQL have corresponding synchronization guarantees.
- Ambiguous outcomes remain fail-closed, preserving UNKNOWN/reconciliation and provider-idempotency behavior.
- v0.2.11 compatibility, Taskfile-first verification, independent review, and release authorization boundaries remain intact.&#x20;

  Pasted markdown(20261226-195202).md

  Pasted markdown(20261226-195202).md



**Implementation acceptance detail:** In memory, acquire the per-key send permit *before* checking the generation; also verify the lease on entry and refresh it before releasing the permit. A provider success followed by permit-commit failure must be recorded as ambiguous, never as no-send.

Proceed with v0.2.12 implementation in the genuine checkout. Keep the isolated snapshot and published v0.2.11 untouched. No v0.2.12 publication without separate authorization.