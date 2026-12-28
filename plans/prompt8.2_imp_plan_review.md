APPROVED — NO STRUCTURAL BLOCKERS

The plan correctly addresses the remaining INV-900 semantic discrepancy and includes an appropriately scoped independent review.

The root-cause fix is correct: distinguish `ErrNoGoverningSOW` from `ErrAmbiguousGoverningSOW` in Core's error mapping instead of treating both as the same condition.&#x20;

prompt8.2_imp_plan.md



Two minor clarifications before execution:

1. **Digest integrity:** Do not describe a content-digest change as caused by lock v2 alone. The lock is excluded from its own digest calculation. Recompute from the exact canonical file bytes and record the actual result.
2. **Ambiguity regression:** Ensure the two-SOW test creates two genuinely applicable, indistinguishable governing candidates, not merely two SOWs belonging to one client.

Everything else is approved.

Proceed with:

- Correct missing-evidence semantics.
- Tightened Acme and INV-900 assertions.
- Two-direction regression coverage.
- Independent working-tree, migration, RLS, historical-record and secret review.
- Full verification and final diff presentation.

Preserve all uncommitted work. **No commit, push, deployment, live migration, provider mutation, or modification of approval digest&#x20;**`b91c09db…`**.**

No further planning round is necessary.