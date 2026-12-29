# Class D feasibility — CHASE on pinned Studio v0.2.12

Question (Issue #1 §7): can the current CHASE architecture be expressed
declaratively as Class D through declarative `MiniappSpec`/Flow
translation, `AgentTurn` admissibility, and signal/wait semantics?
Evidence below is from the pinned module sources in the local module
cache (`miniapp-studio`, `miniapp-studio/sdk`, `miniapp-studio/runtime`
all `@v0.2.12`). No migration was performed.

## What Class D is in v0.2.12

- Durable execution: README "Limitations" — "Class D durable execution
  runs in `t1/durable` + the reference Miniapp; DBOS-backed D remains a
  separately gated option, not the reference path."
- Flow translation: `flowtranslate` straight-line subset
  (Wait → TxApproval → Effect → Tx sites, manifest + fingerprint).
- Declarative spec: `spec.MiniappSpec{App, Data, UI, Workflows,
  Capabilities, Business, Policies, Fixtures, Presentation, Metadata}`
  with CLOSED step/input kinds (unknown kinds fail validation by
  design). An upstream framework request in the pinned tree
  (`plans/evidence/tech-boundary/upstream-framework-request-v1.md`)
  records Class D substrate combinations as closed until a fixed
  framework release ships.

## Findings against CHASE

1. **The consequential lifecycle is already Class D.** The
   approval/send flow is a durable `sdk.Flow` with an
   `sdk.Approval` signal (24h expiry, permission-bound, payload-bound
   via `BindApproval`), `TxApproval` consume, capability `Effect`
   send, and manifest/fingerprint via `flowtranslate`
   (`internal/app/flow.go`). Signal/wait durability, approval
   consumption atomicity, and effect idempotency already live there.
   No declarative re-expression would change its semantics.

2. **The remaining bundle is imperative by necessity, not accident.**
   CHASE registers 12 operations (`internal/app/app.go` commands/
   queries + new persist/flow-start commands, `internal/app/flow.go`
   flow). Their logic — evidence verification algebra, proposal
   canonicalization under races, corpus delivery state machines,
   OAuth/session handling, provider HTTP orchestration across short
   transactions — has no declarative `Workflow` step kinds in
   v0.2.12 (closed kind set; inputs are kind-validated path
   segments, not arbitrary Go). A `MiniappSpec` could describe
   data/UI/capability sections, but every operation handler would
   remain imperative Go behind spec declarations: translation
   without simplification, plus a substrate-gate risk the upstream
   request explicitly flags as unresolved in this version.

3. **`AgentTurn` is inadmissible for CHASE's agent today.**
   `sdk.AgentTurn` panics unless called from an executor-bound
   Task/Item/Run (`sdk/agent.go`). CHASE's agent is an external
   Sprite process long-polling Core endpoints by design (provider
   isolation, zero-CLI approval topology). Adopting `AgentTurn`
   means replacing that topology with a framework-hosted turn — an
   architecture change, not a library adoption — and would need its
   own safety case (prompt/tool admissibility, budget enforcement,
   evidence re-verification points).

4. **Signal/wait semantics needed are already present** where the
   product waits on a human (approval signal). No additional wait
   points exist in the golden path; agent advancement is polling +
   leases, which stage-skip now makes resumable without a second
   durable engine.

## Spike disposition

No compile-only spike was run. The decisive evidence is textual in
the pinned sources (closed step kinds, substrate gating, AgentTurn
binding requirement); a spike constructing a `spec.Workflow` value
would prove only that the type compiles, not that CHASE's handlers
are expressible in it. If a future framework release adds the
missing step kinds/substrate, revisit with a one-operation spike
(dashboard query) before any broader translation.

## Conclusion

**Partially already realized; wholesale declarative Class D
re-expression is not feasible in v0.2.12.** Keep the imperative
bundle + durable approval Flow. Revisit only on a framework release
that (a) opens the Class D substrate matrix, and (b) either extends
workflow step kinds to cover provider-orchestrating handlers or
explicitly blesses imperative handlers behind declarative specs.
