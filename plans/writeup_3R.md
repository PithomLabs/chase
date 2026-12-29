# Building 3R Applications with Miniapp Studio
## How developers and coding agents engineer resilient, robust, and reliable durable software

## 1. The thesis: resilience is an engineering property, not a deployment topology

A common mistake in software architecture is to treat resilience as a consequence of how an application is deployed.

A monolith is assumed to be less resilient than microservices. A worker is treated as fundamentally different from a service. Responsibilities are divided between runtime roles, and the resulting topology is expected to provide reliability.

These are category errors.

Deployment topology determines where code executes, how components communicate, where trust boundaries exist, and which infrastructure failures can affect them. It does not, by itself, determine whether an application can preserve its invariants, recover from interruption, or produce a trustworthy outcome.

A monolith can be robust, resilient and reliable. A microservice architecture can be fragile. A worker can lose its process halfway through a task. A service can receive duplicate requests. A separated agent runtime can fail while its authoritative Core remains available. A perfectly healthy process can still produce an incorrect business decision.

The fundamental engineering problem is therefore not:

- Monolith or microservices?
- Role 2a or Role 2b?
- Worker or service?

The fundamental problem is:

**How do we build software that remains correct under adverse conditions, survives failures, recovers from interruptions, and produces outcomes that can be verified?**

This is the 3R objective:

- **Robust:** withstands unexpected inputs, invalid states, contention, and adverse operating conditions without violating invariants.
- **Reliable:** consistently produces correct, authorized, and verifiable outcomes under its expected operating conditions.
- **Resilient:** recovers from failures and interruptions, continues safely where possible, and reaches a defined state where recovery is not possible.

These properties reinforce one another. Robustness prevents many failures. Reliability governs correct execution. Resilience makes the application recover when prevention is insufficient.

Miniapp Studio exists to make these properties practical and repeatable for Go developers and coding agents.

## 2. Miniapp Studio: a framework for engineering durable applications

Miniapp Studio is a Go application framework, toolchain, and conformance suite—not a hosted application control plane.

It provides shared contracts, typed SDKs, execution primitives, validation and admission, application-support libraries, and conformance mechanisms. Each Miniapp retains ownership of its business domain: its entities, business rules, workflows, decisions, and authorization meaning.

This separation is important.

Developers should not have to independently reinvent durable execution, identity propagation, idempotency, retry policy, audit records, or recovery mechanics for every application. Coding agents should not have to invent their own infrastructure abstractions or infer security rules from prompt instructions.

Studio provides reusable mechanisms and enforceable contracts. The application supplies the domain-specific meaning and decisions.

The result is a framework in which resilience engineering becomes part of ordinary application development rather than a collection of ad hoc fixes added after production failures.

## 3. The three dimensions of 3R engineering

### 3.1 Robustness: preserve invariants under adverse conditions

Robust software does not assume that inputs, dependencies, execution order, or operating conditions will always be correct.

It establishes boundaries and enforces them.

Miniapp Studio contributes to robustness through several layers:

**Typed contracts and constrained application surfaces.** The API v3 SDK provides explicit operation and capability declarations. Admission derives contract facts from the application and checks them against its declared contract. Missing, unsupported, or inconsistent declarations fail closed.

**Identity, tenancy, and authorization.** Kernel K1–K3 provide identity, tenant context, and authorization foundations. These are not optional conventions that an agent is merely instructed to follow. They are enforced at the appropriate execution and admission boundaries.

**Audit and journal boundaries.** K4 and K5 distinguish audit evidence from execution state and journaled operation state. Application code should not invent a second source of authority or treat telemetry as proof that a business operation occurred.

**Fencing and idempotency.** K6 provides ownership and idempotency machinery. Fencing protects against stale workers and competing attempts acting as though they still own an operation.

**Boundary enforcement.** Admission constrains unsupported imports, database access from restricted roles, direct provider transport, unsupported targets, and undeclared capabilities. Runtime checks remain responsible for conditions that static analysis cannot prove.

Robustness is not achieved by adding more `if` statements to individual handlers. It comes from identifying system invariants and enforcing them at the boundary that owns them.

### 3.2 Reliability: make outcomes correct, consistent, and verifiable

Reliability is not simply the percentage of HTTP requests that return a success status.

A business operation may involve a database write, an external provider call, a message delivery, an approval, and a reconciliation step. Returning HTTP 200 does not establish that the overall business operation has completed correctly.

Miniapp Studio provides mechanisms to manage these outcomes.

**K5 — Journal:** records operation and effect state so execution has a durable record rather than relying on process memory.

**K6 — Idempotency:** provides stable operation identity and ownership controls so duplicate delivery or a repeated execution does not automatically produce duplicate effects.

**K7 — Retry:** supplies a typed retry runner with explicit attempt limits, backoff, deadlines, jitter, and server-provided Retry-After handling. It does not decide which application errors are retryable. The caller owns that classification.

**K8 — Receipts:** provides a separate evidence layer for verifiable operation outcomes.

The distinction between a failed operation and an ambiguous operation is especially important.

A read-only request that times out may be safe to retry. A payment, email, or other external mutation that times out after transmission may already have succeeded. Retrying it blindly could create a duplicate.

The Studio retry mechanism explicitly distinguishes:

- **Retryable:** another bounded attempt is appropriate.
- **Terminal:** stop; another attempt is not justified.
- **Ambiguous:** the outcome is unknown and must be reconciled rather than blindly retried.

This is a foundational reliability principle: **never turn uncertainty about an external effect into an assumption that the effect did not happen.**

Reliability also requires evidence. Applications need to distinguish a real provider result from a simulated response, an in-memory observation from a persisted record, and a passing unit test from a verified hosted operation.

### 3.3 Resilience: recover instead of starting over

Resilience addresses what happens after something goes wrong.

Processes terminate. Machines restart. Networks partition. Providers return 429 or 503 responses. Workers lose leases. A human approval may take hours. An operation may be interrupted between two durable steps.

A resilient application does not assume that the process executing a workflow will remain alive until completion.

It persists the state necessary to continue.

Miniapp Studio provides several complementary mechanisms:

**Durable workflows.** T1 `durable` provides versioned workflow definitions, fenced turns, waits and signals, and crash recovery over memory or PostgreSQL stores. Its current workflow model uses sequential steps. A workflow can park for an external condition or human decision and resume without depending on the original process remaining alive.

**Durable worker execution.** T1 `river` centralizes tenant-fenced workers, durable resume, and sweep mechanisms. Work is not made durable merely because it runs in a background goroutine.

**Fenced execution.** The kernel's execution machinery supports single-winner claims, ownership fencing, redrive, and convergence after cancellation or interruption. A stale worker must not be able to complete an operation after another execution has taken ownership.

**Retry and fault containment.** K7 handles bounded retry policy. T1's `resilience` package provides deadlines, timeouts, breakers, bulkheads, and load shedding. Retry authority remains with K7 and the durable scheduling layer; these mechanisms are deliberately separated.

**Lifecycle and observability.** T1 provides lifecycle management for startup, readiness, drain, and telemetry flush, along with structured logs, metrics, traces, and correlation. Observability failures must not change business outcomes.

One important implementation distinction should be preserved: the T1 catalogue lists the `resilience` package as a tested library, but it does not yet have reference-application call sites in the Golden Path. Its availability is not proof that every Miniapp has adopted it. Each application must use the relevant mechanisms and verify its own failure modes.

## 4. Why topology is not the 3R architecture

The 3R objective applies across deployment choices.

### Monolith versus microservices

A monolith can use durable workflows, idempotent operations, transaction boundaries, retry policies, fencing, and reconciliation. A microservice system needs these mechanisms too, often with additional network and coordination failure modes.

Splitting a system into services does not make its operations durable. It may actually introduce more partial-failure scenarios that the application must manage.

The correct question is not how many deployable units exist. It is whether the application has explicit ownership, durable state, bounded execution, and recovery semantics.

### Role 2a versus Role 2b

Role separation addresses trust, authority, and execution responsibilities.

Role 2a can host a dedicated conversational runtime that produces proposals without becoming the business authority. Role 2b owns the deterministic Core, durable state, authorization decisions, and business execution.

That is an important security and authority boundary. But it does not, by itself, make a business process resilient.

The complete application must still handle a disconnected Sprite, an expired run lease, a failed Core request, a provider outage, a duplicated delivery, or an interrupted workflow.

The application is durable because its authoritative state and execution contracts survive those events—not because it has two roles.

### Workers versus services

A worker is an execution mechanism. A service is an interface or process boundary. Neither is inherently more reliable.

A resilient worker needs durable work identity, bounded execution, ownership control, idempotency, and recovery. A resilient service needs the same principles for requests and operations that outlive a single response.

Both should converge on the same canonical business operations and durable records. Neither should create a competing source of truth.

**The 3R architecture is therefore orthogonal to deployment topology.** Topology defines boundaries. Resilience engineering defines how the application behaves across those boundaries.

## 5. How Miniapp Studio empowers developers and coding agents

The most important benefit of Miniapp Studio is that it makes resilience engineering reusable and enforceable.

A developer or coding agent should be able to focus on the business problem instead of reconstructing the platform's execution and safety infrastructure.

### A shared authoring model

Developers and coding agents work against the same Go framework, API v3 SDK, contracts, capabilities, and validation rules.

The coding agent can discover supported capabilities, use approved scaffolds, inspect Skills, implement typed operations, and request actionable admission diagnostics.

It does not need to understand internal database schemas, credential custody, or every infrastructure implementation detail to build a correct Miniapp.

The agent's job is to implement the application. Studio supplies the constrained framework and verifies the resulting application against its contracts.

### Enforceable rules rather than prompt-only instructions

An instruction such as "always use idempotency" is not sufficient.

A coding agent can misunderstand it. A future agent can forget it. A developer can accidentally bypass it.

Studio makes important rules enforceable through SDK contracts, admission, runtime authorization, kernel primitives, and conformance tests.

This changes the relationship between AI and software engineering.

Instead of relying on the coding agent to remember every architectural rule, the framework makes the correct implementation path discoverable and checks whether the application actually follows it.

### Reuse instead of reinvention

When an agent encounters a requirement for retries, durable execution, approvals, provider calls, or evidence, it should first discover and use the existing Studio facility.

It should not build a private retry loop, a second idempotency system, an alternative workflow engine, or an unofficial provider transport simply because that is the quickest local implementation.

The framework's freeze and growth-gate discipline reinforces this: reuse existing contracts; prove a genuine cross-application gap before proposing a framework extension; keep domain-specific behavior in the Miniapp.

### Evidence-driven autonomy

Coding agents can perform substantial implementation and verification autonomously, but autonomy must not be confused with unrestricted authority.

Agents should investigate failures, reproduce defects, identify the violated invariant, implement the smallest durable correction, and add regression tests. They should report what was actually verified and distinguish unit tests, database tests, simulations, and live provider evidence.

Owner-controlled credentials, production deployment, migrations, and consequential external changes remain subject to the appropriate authorization.

This allows developers to delegate implementation without delegating away control of business authority or production risk.

## 6. A practical example: recovering from an external provider outage

Consider an application that searches for evidence in an external document provider.

It discovers several candidate documents through an index and then fetches the authoritative document versions for verification.

The document provider starts returning HTTP 503.

A fragile application might retry in an unbounded loop, fail the entire business process immediately, ask the user to start over, or continue using unverified search results.

A 3R application behaves differently.

**Robustness:** It validates each candidate against authoritative metadata and content. An index result is only a candidate, not proof. A permanent version mismatch is not treated as a transient outage.

**Reliability:** It uses a bounded read-only retry policy, respects the provider's Retry-After instruction, records the failure classification, and does not report unverified evidence as verified.

**Resilience:** If the transient outage remains unresolved after the permitted attempts, the application records a recoverable failure state, preserves the logical run, and allows the workflow to resume with fresh execution authority. It does not require the user to recreate the business request.

If a candidate has a permanent verification failure, the application fails closed according to its business rules. If the external operation were a mutation with an uncertain outcome, it would reconcile rather than blindly retry.

The important result is that the application knows the difference between:

- A temporary inability to complete an operation.
- A permanent rejection or invalid state.
- An operation whose external outcome is unknown.
- A successfully completed and verified business action.

That distinction is what turns failure handling into engineering rather than guesswork.

## 7. An engineering method for building 3R applications

Miniapp Studio encourages a repeatable development discipline.

1. **Identify the invariant.** Define what must remain true even when requests are duplicated, workers restart, providers fail, or execution is interrupted.

2. **Identify the authority.** Determine which component owns the canonical business state and which components are merely execution agents, adapters, or proposal producers.

3. **Classify operations.** Distinguish read-only, reversible, irreversible, and externally ambiguous operations. Do not apply the same retry rules to all of them.

4. **Choose the existing Studio primitive.** Use the kernel, SDK, T1 packages, durable workflows, effects, and provider boundaries before introducing application-specific machinery.

5. **Define recovery semantics.** Decide what is persisted, what can be retried, what can be resumed, what must be reconciled, and what must fail closed.

6. **Bound every execution path.** Define deadlines, attempt limits, concurrency boundaries, timeouts, and resource limits. Unbounded retries and unbounded work are not resilience.

7. **Test failures deliberately.** Exercise crashes, duplicate delivery, stale ownership, provider timeouts, malformed responses, cancellation, expired leases, and recovery after restart. Use deterministic fault injection rather than relying on timing luck.

8. **Produce verifiable evidence.** Keep durable operation records, audit evidence, receipts, test results, and explicit distinctions between simulated and live behavior.

9. **Verify the real deployment boundary.** A local test cannot prove a hosted provider, network, credential, or deployment path. Promote through explicit environment gates and verify the behavior that matters in the target environment.

This method is equally applicable whether the application has one process or several, synchronous handlers or background workers, one runtime role or multiple trust-separated roles.

## 8. The Golden Path: proving the mechanisms in applications

Miniapp Studio's reference Golden Path demonstrates how the primitives compose into application behavior:

- **Class A:** synchronous reads through ingress, identity context, application authorization, and a database transaction.
- **Class B:** asynchronous effects through River, fenced workers, and kernel effect, journal, idempotency, and receipt machinery.
- **Class C:** bounded batches with stable batch identity, per-record idempotency, durable cursors, and resume without reprocessing.
- **Class D:** durable workflows that can park for human approval and resume, while ambiguous provider outcomes are recorded as UNKNOWN and reconciled.

These are not four different resilience architectures. They are different execution patterns using shared contracts and primitives.

The reference application demonstrates the intended composition. Each real Miniapp still has to implement its business-specific failure classification, authorization rules, workflow semantics, provider behavior, and acceptance evidence. Simulated provider tests must not be confused with live provider verification.

## 9. What Miniapp Studio deliberately does not do

Miniapp Studio does not promise that infrastructure will never fail.

It does not turn every operation into an automatically retryable operation. It does not guess whether an ambiguous external effect succeeded. It does not make an application secure merely by splitting it into roles. It does not move business decisions into generic framework code.

Instead, it supplies the mechanisms that let an application handle those responsibilities correctly:

- Identity, tenancy, authorization, audit, journal, idempotency, retry, and receipts.
- Typed application contracts and enforceable admission.
- Durable workflows, waits, signals, fencing, and recovery.
- Worker, provider, lifecycle, and observability support.
- Conformance and fault-injection facilities.
- A shared development model that both humans and coding agents can use.

The framework deliberately owns mechanics, not business meaning. An application remains responsible for deciding whether a failure is retryable, whether a workflow can continue, whether a document is authoritative, and whether an external action is authorized.

That separation prevents a generic framework from becoming a second business authority.

## 10. The objective: durable applications, not fashionable topologies

The goal of Miniapp Studio is not to persuade developers to adopt monoliths, microservices, workers, services, or a particular number of runtime roles.

Those are implementation and deployment decisions.

The goal is to make developers and coding agents capable of building applications whose correctness does not depend on every process staying alive, every network request succeeding, every provider responding, or every task executing exactly once in the physical world.

A durable application knows what it is doing, records what it has done, protects who is allowed to do it, recognizes what remains uncertain, and knows how to recover.

That is the 3R standard:

**Robust** enough to preserve its invariants under adverse conditions.

**Reliable** enough to produce correct and verifiable outcomes.

**Resilient** enough to recover from interruption without losing the integrity of the business process.

Miniapp Studio makes these capabilities reusable for developers and enforceable for coding agents.

**The architectural question is not whether the application is a monolith or a microservice system, whether execution happens in Role 2a or Role 2b, or whether work runs in a worker or a service. The question is whether the whole application is engineered to be robust, reliable, and resilient.**

Build the 3R application. Choose the topology that serves it.

---

## Technical references

The following Miniapp Studio sources define the mechanisms and boundaries described above:

- [Miniapp Studio README — framework, kernel, roles, and architecture](https://github.com/PithomLabs/miniapp-studio/blob/main/README.md)
- [Kernel README — K1–K8 and conformance architecture](https://github.com/PithomLabs/miniapp-studio/blob/main/kernel/README.md)
- [Kernel K7 retry runner](https://github.com/PithomLabs/miniapp-studio/blob/main/kernel/retry/retry.go)
- [T1 application-support catalogue](https://github.com/PithomLabs/miniapp-studio/blob/main/docs/v0.1/t1-catalogue.md)
- [T1 minirun mapping and frozen execution semantics](https://github.com/PithomLabs/miniapp-studio/blob/main/t1/MINIRUN.md)
- [API v3 authoring and admission contract](https://github.com/PithomLabs/miniapp-studio/blob/main/docs/architecture/api-v3-authoring.md)
- [Golden Path reference Miniapp](https://github.com/PithomLabs/miniapp-studio/blob/main/docs/v0.1/golden-path.md)
- [Coding-agent operating instructions](https://github.com/PithomLabs/miniapp-studio/blob/main/AGENTS.md)
- [Agent-driven development and delivery protocol](https://github.com/PithomLabs/miniapp-studio/blob/main/AGENTS_PROTOCOL.md)
- [Framework freeze and coding-agent guidance](https://github.com/PithomLabs/miniapp-studio/blob/main/docs/architecture/freeze-guidance.md)