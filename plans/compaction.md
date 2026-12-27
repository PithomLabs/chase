Objective
- Implement CHASE remediation per plans/plan6.1_review.md to reach local and live demo readiness for January 1, while focusing CHASE business logic on Miniapp Studio API v3 and delegating framework plumbing/infrastructure to Studio v0.2.12.
Requirements
- Use plans/plan6.1.md, plans/plan6.1_review.md, plans/adv_review_prompt6.md, plans/prompt6.1.md, and plans/plan6_prompt6.md as governing implementation guidance.
- Zero Owner CLI: no Owner terminal commands, no Owner-entered/copied credentials, DSNs, tokens, or private keys; Owner only uses browser dashboards, OAuth consent, chat decisions, and CHASE browser UI.
- All repeatable operations are coding-agent Taskfile operations; no secrets printed or persisted.
- Gmail Option A/B remains Owner-pending; keep CHASE_GMAIL_SEND_MODE=disabled and refuse live send until explicit Owner decision.
- Do not modify Miniapp Studio, F1, or plans/ files; preserve owner planning files and evidence.
- Do not perform live deployment, provisioning, Gmail send, Stripe/Resend/model external actions, or corpus delivery without Owner authorization.
- Preserve API v3 boundaries, framework-owned authorization/durable execution/effects/RLS/receipts/recovery, truthful LOCAL PASS/LIVE PASS/BLOCKED/NOT RUN labels, and “maximal engine, minimal interface” business-language UI.
Decisions
- Baseline reviewed commit is 7d18f19af4ff7fd2f83b6c9e4f50fcc579fe4a04 on main; parent b2ccdcd6da03974c2534337436ea83e2b397192b.
┃…- Implement all shared remediation now; keep Gmail Option A/B branches documented and live send gated.
- Key provisioning: remove unused worker inbound private-key requirements; retain Core signing key and Agent component identity; workers accept Core-issued audience/operation-scoped bearer tokens; use agent-run Taskfile/authenticated Fly API path with env/browser-mediated auth fallback.
SubagentsShellTerminalsescshow inactive ctrl+atabs ←/→
- Gmail case binding: deterministic Core-controlled thread-to-case bindings plus configured client/invoice matching; do not trust agent classification or sender identity alone; unmapped/ambiguous threads stay excluded until trusted mapping or one-time Owner confirmation.
- BuildSync dedupe: client-supplied idempotency nonce with server fallback; logical key gmail-sync:<nonce>; equivalent retry-safe Stripe checkout semantics.·DeepSeek V4.1 Flash 1214OpenRouter·max
- Implement full B1 UNKNOWN/reconcile fix now even though live send is gated.
- Browser acceptance: use existing local Chrome/Playwright tooling where possible; add small harness if needed; no unnecessary dependency; document Owner-browser acceptance.esc interrupt200.8K (19%) · $0.30 · 99.8% cache
- Plan6.1 review required refinement: per-process worker JTI cache alone is insufficient; implement durable replay protection across restarts or equivalent Core-controlled operation-scoped capability/idempotency design, without accidentally rejecting legitimate multi-step agent operations.
- Add recovery tests/docs as recommended: periodic sweep registration after Core start, stuck-workflow redrive via sweep worker (not direct call), failed-enqueue error, restart preserving pending Flow; otherwise explicitly mark periodic/restart sub-behaviors NOT VERIFIED.
- Fly auth fallback: if agent has no usable browser/display for fly auth login, Owner supplies FLY_API_TOKEN through platform/agent-runner environment; coding agent reads env name only, never prints value.
- Option A later requires a bounded Core-owned Gmail transport implementation (vault token → Authorization header injection on send Effect) before live send; without it, live send remains blocked/functionally Option B.
- Plan and review files were written/read as requested: plans/plan6.1.md, plans/plan6.1_review.md; all eight AGENTS*.md files under /home/chaschel/Documents/go/miniapp-studio-0.2.12 were read.
Work State
Completed
- Original independent adversarial reviews and remediation review completed and written: plans/adv_review_prompt5.md, plans/adv_review_prompt6.md.
- plans/plan6.1.md written verbatim from agreed plan; plans/plan6.1_review.md read and approved.
- Read all Studio governance files: AGENTS.md, AGENTS_FRAMEWORK.md, AGENTS_PROTOCOL.md, AGENTS_DEVT.md, AGENTS_CONTAINER.md, AGENTS_ZERO_CLI.md, AGENTS_GUIDELINES.md, AGENTS_TODO.md.
- Baseline local verification at 7d18f19: go mod verify, gofmt -l ., go vet ./..., go build ./..., go test ./... -count=1 exit 0; ./scripts/test-db.sh -v 57 top-level / 100 PASS events / 0 FAIL / 0 SKIP; ./scripts/test-db.sh -race exit 0; go run ./cmd/chase-core -verify-corpus exit 0 (documents=4 messages=6).
- Baseline Miniapp Studio worktree clean at b7908b1142733347ea29c09eb0617a000a412ba3; F1 untouched; no framework module replaces.
- Implementation started for Phase 0:
- Created internal/store/migrations/000003_demo_readiness.up.sql and .down.sql: chase_gmail_thread_bindings, chase_evidence_refs.run_id, chase_token_nonces, forced RLS policies.
- Created internal/store/gmail_bindings.go: GmailThreadBinding, GetGmailThreadBinding, BindGmailThread.
- Created internal/store/token_nonce_store.go: ConsumeCoreTokenNonce.
- Created internal/store/role_check.go: VerifyRuntimeRole.
- Edited internal/store/repository.go: Gmail message upsert now fills case columns on conflict; added InsertEvidenceRefForRun and GetEvidenceRefsForRun.
- Edited internal/host/config.go: added MigrationDatabaseURL from CHASE_MIGRATION_DATABASE_URL.
- Edited internal/host/host.go: added MigrationPool, migration URL requirement for non-local mode, separate migration pool/migrator path, runtime role verification, closePools, and runtime h.KS opened after migrations.
Active
- Implementing the remaining plan phases; current edits are uncommitted and not yet compiled/tested after the latest changes.
- Next implementation areas: A1 auth/UI 401/403 split, A2/A4 Gmail case-scoped retrieval and retry-safe sync, A3 server-issued evidence draft IDs/SOW checks, A5/A6 durable JTI replay + key provisioning cleanup, B1/B2 UNKNOWN/reconcile and disconnect auth, C1/C2 zero-CLI docs/preflight and DB role separation, UI polish/browser harness, tests.
Blocked
- Live Fly, Neon, Google OAuth/Gmail, Box, Pinecone, Stripe, Resend, model Connector, provider-backed corpus, and deployment are BLOCKED/NOT RUN absent Owner credentials/authorization.
- Gmail Option A vs Option B remains Owner-pending; implementation must both branch and keep live send disabled.
- No live external action has been performed or is authorized.
Next Move
1. Finish Phase 0 wiring: compile-check current migration/store/host changes; update tests/config as needed for MigrationDatabaseURL and runtime role checks.
2. Implement A1 auth/UI status split (401 missing session, 403 unauthorized member) and no-session HTTP test.
3. Implement A2/A3/A4 Gmail binding/sync/evidence draft changes and tests.
4. Implement durable JTI replay protection (prefer Core-controlled durable consumption for worker tokens; Core DB replay table) and remove dead worker private-key settings; add provisioning Taskfile/preflight.
5. Implement B1/B2 send safety/auth fixes and recovery tests/clarifications.
6. Implement C1/C2 docs, preflight vocabulary/format validation, and live runtime DB role separation.
7. Improve one-screen UI in business language and add smallest available Chrome/Playwright browser smoke test.
8. Run full local gates after changes: go mod verify, gofmt -l ., go vet ./..., go build ./..., go test ./..., go test -race ./..., ./scripts/test-db.sh -v, ./scripts/test-db.sh -race, plus focused security/RLS/acceptance/corpus targets; only then report readiness and remaining Owner gates.
Relevant Files
- plans/plan6.1_review.md: latest approval and required refinements.
- plans/plan6.1.md: agreed implementation plan.
- plans/adv_review_prompt6.md: 10 new/remaining findings and closure context.
- plans/plan6_prompt6.md: Q1–Q8 decisions and extra UX/zero-CLI requirements.
- internal/host/host.go: migration pool, runtime role verification, host wiring.
- internal/host/api.go: auth status, owner routes, agent endpoints, SSE/HTTP behavior.
- internal/host/auth.go: OIDC/Gmail OAuth, disconnect authorization.
- internal/host/gmail.go: Gmail sync/token/unknown recording.
- internal/app/service.go: Gmail case context, evidence verification, proposal flow.
- internal/app/app.go: API v3 Query/Command registrations and nonce logic.
- internal/providers/gmail.go: Gmail capability UNKNOWN/reconcile behavior.
- internal/providers/worker_http.go: worker token verification/operation allowlists.
- internal/security/service_token.go: Core/component token claims and replay integration.
- internal/store/migrations/000003_demo_readiness.up.sql: new schema.
- /home/chaschel/Documents/go/miniapp-studio-0.2.12/AGENTS.md: Studio operating constraints reference.
Important Context
- Current repo state is dirty with new uncommitted implementation changes plus untracked owner planning files (plans/adv_review_prompt5.md, adv_review_prompt6.md, plan5_prompt5*.md, plan6.1*.md, plan6_prompt6.md, prompt*.md, review_prompt5.md, etc.); do not commit/revert owner files.
- Existing local test environment has /usr/bin/google-chrome, Node v26.13.1, npm/npx, and Playwright cache available; verify usability before adding dependencies.
- Current code baseline had 57 top-level/100 total PG18 passes and race pass; after latest edits tests must be rerun.
- Critical remaining defects from review to fix: dashboard 401/UI sign-in, live Gmail messages lack case IDs/FetchGmail unwired, draft endpoint trusts agent evidence refs, Gmail sync constant logical key, UNKNOWN/reconcile transitions, disconnect owner check, token replay, key provisioning/dead worker keys, zero-CLI docs/preflight, production migration/runtime role separation.
- Chatgpt review specifically rejected treating per-process worker JTI cache as complete replay protection; durable/restart-safe replay or Core-controlled equivalent is mandatory; also ensure multi-step agent operations are not rejected by reusing one single-use token across different operations.
- Existing AGENTS*.md under Miniapp Studio require API v3 business boundaries, no parallel dispatchers/effect engines/auth frameworks/schedulers, framework-owned persistence/tenancy/durable effects, tenant/principal trusted ingress, no Miniapp Studio modifications, truthful evidence, and no Owner CLI delegation.
- User requested no implementation in Plan mode earlier; current user instruction now is “go per plans/plan6.1_review.md”, authorizing implementation.