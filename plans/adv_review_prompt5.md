# A. Executive verdict

| Verdict area | Verdict | Explanation |
|---|---|---|
| Local implementation correctness | **CONDITIONAL** | The module verifies, builds, vets, formats cleanly, and the local PostgreSQL golden-path suite passes. However, the passing local golden path runs entirely against synthetic data and local HTTP doubles. Source review found material correctness defects in evidence verification, Gmail outcome handling, live provider adapters, and durable-flow recovery. |
| Security and tenant isolation | **FAIL** | Any verified Google account can obtain a session for the configured tenant, OIDC/Gmail mailbox binding is not owner-bound, all Core/workers/agent share one symmetric service-token secret, and several owner endpoints bypass API v3 authorization. These are confirmed source-level defects. |
| API v3 / framework compliance | **CONDITIONAL** | The approval path genuinely uses `sdk.Flow`, `sdk.Wait`, `sdk.TxApprovalAs`, `sdk.Deliver`, and framework approval revalidation. But the host does not wire `EnqueueResumeFor` or the framework sweep worker/periodic job, does not bind Gmail credentials, has no `miniapp.json`/admission proof, and exposes non-API-v3 owner endpoints including Stripe checkout. |
| January 1 live-demo readiness | **NOT READY** | The required provider-backed corpus and deployment path do not exist; Gmail send has no live credential binding; Box/Pinecone live adapters fail required invariants; live OAuth, Fly, Neon, provider, Stripe, Resend, and model paths are `BLOCKED`/`NOT VERIFIED`; and the qualified Gmail credential decision remains pending. |

The local command results were:

- `go mod verify` — exit 0.
- `gofmt -l .` — empty output, exit 0.
- `go vet ./...` — exit 0.
- `go build ./...` — exit 0.
- `go test ./... -count=1` — exit 0.
- `go test -race ./... -count=1` — exit 0.
- `go run ./cmd/chase-core -verify-corpus` — exit 0; output reported `documents=4 messages=6`.
- `./scripts/test-db.sh -v` — exit 0; **31 top-level PASS, 0 FAIL, 0 SKIP** (not 36); log `/tmp/opencode/chase-testdb.log`.
- `./scripts/test-db.sh -race` — exit 0; log `/tmp/opencode/chase-testdb-race.log`.
- Final repository state: branch `main`, HEAD `b2ccdcd6da03974c2534337436ea83e2b397192b`; only untracked `plans/prompt3_imp.md` and `plans/prompt5.md`. No CHASE, Miniapp Studio, or F1 files were modified by this review.

---

# B. Critical findings

## CHASE-P0-01 — Any verified Google account can obtain a 24-hour tenant session

- **Severity:** P0
- **Confidence:** Confirmed (source); live OAuth `NOT VERIFIED`
- **Title:** OIDC callback does not enforce owner membership or identity binding.
- **Location:** `internal/host/auth.go:64-82` (`handleGoogleLogin`), `internal/host/auth.go:117-153` (`verifyGoogleIDToken`), `internal/host/auth.go:155-186` (`handleGoogleCallback`); `internal/store/migrations/000001_chase_core.up.sql:13-19` (`chase_memberships`, never consulted).
- **Violated invariant:** Only the pre-provisioned Owner/member of the tenant may obtain a Core session; a verified Google email must map to an authorized tenant membership.
- **Attack/failure sequence:** An attacker with any Google account visits `/auth/google/login`, completes Google consent, and returns to `/auth/google/callback`. Core exchanges the code, calls the configured tokeninfo endpoint, checks only `aud` and `email_verified`, and then calls `Sessions.Create` with `Tenant: h.Cfg.TenantID`, `Principal: email`, and a 24-hour TTL. No query checks `chase_memberships`, `Cfg.OwnerEmail`, or any role. The attacker can then call `/api/dashboard` (session-only), `/api/gmail/sync` (session-only), and `/api/stripe/checkout` (session-only), exposing tenant data and starting Stripe checkout sessions. API v3 approval commands still require grants keyed to the configured Owner principal, so this specific sequence does not directly approve a Gmail send unless the attacker controls the Owner email, but it compromises the tenant boundary and external checkout initiation.
- **Additional auth weaknesses in the same root area:** login state is kept in process memory and is not bound to a browser cookie; no nonce or PKCE is used; tokeninfo validation checks only `aud` and `email_verified` locally, relying on the configured tokeninfo URL for issuer/expiry/signature checks.
- **Impact/trust boundary:** Owner/browser → Core authentication boundary; tenant data confidentiality; unauthorized Stripe checkout initiation; unauthorized Gmail synchronization. Cross-tenant isolation is also weak if the single pre-provisioned tenant model is ever extended.
- **Reproduction evidence/missing proof:** Source path is direct and unambiguous. No OAuth callback test exists; all host tests use `CreateSession` or direct `Host` helpers. Live Google OAuth was not run because credentials/config are unavailable (`BLOCKED`).
- **Why tests missed it:** `TestHostBuildSeedAndDashboard`, `TestGoldenPathRole2AAgentApprovalGmailSend`, and adversarial tests create sessions directly or use the configured owner email. There is no test for an uninvited Google email, no membership test, and no OAuth callback test.
- **Minimum remediation:** Reject login unless the verified email exists in `chase_memberships` for the tenant with an owner role (or matches the configured Owner identity); fail closed for unknown emails. Add nonce/PKCE and browser-bound state cookie handling; validate token issuer/audience/expiry using a pinned verifier or trusted tokeninfo endpoint; add tests for non-member email rejection, stale/missing state, nonce mismatch, and wrong issuer/audience.

## CHASE-P0-02 — One shared symmetric service-token secret permits cross-boundary token forgery

- **Severity:** P0
- **Confidence:** Confirmed (source)
- **Title:** Core, all workers, and the agent share one `CHASE_SERVICE_TOKEN_SECRET`; tokens have no operation scope, issuer, or revocation.
- **Location:** `internal/security/service_token.go:23-95` (`ServiceClaims`, `Sign`, `Verify`); `internal/host/host.go:78-85`; `cmd/chase-agent/main.go:20-38`; `cmd/chase-provider-worker/main.go:20-27`; `cmd/chase-notification-worker/main.go:18-24`; `cmd/chase-inference-worker/main.go:18-24`.
- **Violated invariant:** Each constrained worker and the Role 2a agent must have an independent credential boundary; compromise of one component must not allow impersonation of Core or another worker/audience.
- **Attack/failure sequence:** A compromised Inference Worker, Notification Worker, Provider Worker, or agent environment containing `CHASE_SERVICE_TOKEN_SECRET` constructs `security.ServiceClaims` and signs a token for any audience. The same HMAC key is used by Core and every worker, and `Verify` checks only tenant/principal non-emptiness, audience, and expiry. There is no issuer, no operation/scope claim, and no revocation list. Concrete consequences:
  - Forge a `chase-provider-worker` token for any tenant and call `/v1/box/verify`, `/v1/box/evidence-index`, `/v1/pinecone/upsert`, `/v1/pinecone/query`, or `/v1/stripe/checkout`.
  - Forge a `chase-notification-worker` token with arbitrary tenant and arbitrary `To`/`Subject`/`Text` and invoke the Notification Worker.
  - Forge `chase-agent-poll` or `chase-agent-run` tokens with `Role: "role-2a"` for any tenant/principal; the agent command itself does this by default when `CHASE_SERVICE_TOKEN_SECRET` is present (`cmd/chase-agent/main.go:22-38`).
  - Because Provider Worker trusts the token tenant and accepts caller-supplied namespaces/folders, this crosses tenant and provider credential boundaries.
- **Impact/trust boundary:** Core ↔ Personal Agent, Core ↔ Provider Worker, Core ↔ Notification Worker, Core ↔ Inference Worker, and worker ↔ provider credential boundaries. A single worker compromise becomes arbitrary tenant and provider-operation authorization.
- **Reproduction evidence/missing proof:** Source confirms identical secret parsing/use in every binary. Existing tests (`internal/providers/worker_test.go:32-76`, `internal/security/service_token_test.go`) only test same-codec token acceptance, wrong audience, bogus signature, and body-vs-token tenant mismatch. There is no per-worker key test, no cross-worker forgery test with distinct keys, no operation-scope test, and no revocation test.
- **Why tests missed it:** The test matrix uses one codec for all servers and clients, and exercises only malformed/expired/wrong-audience tokens. It cannot detect a shared-secret architecture because the tests instantiate the same secret everywhere.
- **Minimum remediation:** Replace the single shared HMAC secret with separate per-service credentials (separate keys, asymmetric signatures or mTLS, or a framework credential broker), include issuer/audience/operation/tenant/principal claims, validate allowed operations per endpoint, and add revocation/rotation. Do not distribute `CHASE_SERVICE_TOKEN_SECRET` to the agent. Add negative tests proving a worker key cannot mint another worker’s or agent’s token.

## CHASE-P1-01 — Live Gmail send Effect has no OAuth credential binding

- **Severity:** P1
- **Confidence:** Confirmed (source); live provider result `BLOCKED`
- **Title:** Approved Gmail send posts without an Authorization header; local Gmail success is only an unauthenticated HTTP double.
- **Location:** `internal/host/host.go:261-274` (`fx.NewConn` and `execb.BindCapability` with no credential minter/binding); `internal/host/host.go:332-342` (vault constructed but only stored on `Host`); `internal/providers/gmail.go:38-69` (`GmailSendCapability.Call` sends only `Content-Type`); `internal/host/gmail.go:19-83` (vault token refresh is only used by `SyncGmail`, not by the send capability).
- **Violated invariant:** An approved Gmail send must execute using the tenant’s authorized Gmail mailbox credential through the approved Miniapp Studio credential path; the local double must not stand in for live OAuth proof.
- **Attack/failure sequence:** In live mode, the Flow apply step calls `sdk.Effect` for the registered Gmail capability. `GmailSendCapability.Call` invokes `conn.Do` with `Header: {"Content-Type": "application/json"}`. `fx.Conn` only injects `Authorization` when the engine has a credentialed binding and calls `BindCredentials`; `host.Build` never calls `BindCredentials`. The request therefore has no bearer credential and Google Gmail returns 401/403 (or fails authentication). The local golden test succeeds only because `internal/host/golden_test.go:108-172` accepts any POST without checking `Authorization`; `internal/providers/worker_test.go:109-146` also never asserts an auth header.
- **Impact/trust boundary:** Core → Gmail provider boundary; January 1 approved-send path is nonfunctional live. The vault does hold encrypted refresh tokens and `SyncGmail` can mint an access token for reading, but that credential is never connected to the send Effect.
- **Reproduction evidence/missing proof:** Source confirms no `BindCredentials`/credential minter in host wiring and no Authorization header in `GmailSendCapability`. `TestGoldenPathRole2AAgentApprovalGmailSend` only asserts local `gmailHits == 1` and MIME content, not credential headers. Live Gmail send is `BLOCKED`/`NOT VERIFIED` without owner credentials and the pending Owner option decision.
- **Why tests missed it:** The local Gmail double deliberately ignores auth headers; the capability unit test checks path/body and response parsing only; the golden test uses `GmailKey` and a fake connection row but never exercises token refresh for send. The test suite therefore proves only Flow orchestration and unauthenticated local HTTP behavior.
- **Minimum remediation:** Resolve the Owner’s pending Gmail decision (Option A bounded Core-owned Gmail transport exception or Option B no-send demo). If Option A, bind the vault/access-token minter to the Gmail capability through the approved framework credential mechanism or a tightly bounded Core-owned transport that is used only by the Flow Effect, never by HTTP handlers/agent code; fail closed on missing credential. Add tests asserting `Authorization: Bearer ...` for send/reconcile and live-gate proof; if Option B, remove any live-send claim and gate the UI to no-send behavior.

## CHASE-P1-02 — Gmail OAuth callback does not verify the connected mailbox is the Owner’s mailbox

- **Severity:** P1
- **Confidence:** Confirmed (source); live OAuth `BLOCKED`
- **Title:** Any session can bind a tenant-wide Gmail connection to an arbitrary Google mailbox.
- **Location:** `internal/host/auth.go:196-260` (`handleGmailConnect`, `handleGmailCallback`); `internal/store/repository.go:149-161` (`UpsertGmailConnection`); `internal/store/migrations/000001_chase_core.up.sql:93-101` (`chase_gmail_connections` primary key tenant_id).
- **Violated invariant:** The mailbox connected to the tenant must be the Owner-authorized Google mailbox belonging to the tenant; Gmail OAuth callback must verify the returned Google identity against the session/owner and membership.
- **Attack/failure sequence:** An attacker who has a tenant session (directly enabled by P0-01) calls `/gmail/connect`; Core stores an OAuth state containing `Tenant` and `Principal` from the session. The attacker completes Google consent with the attacker’s own Gmail account. `/gmail/callback` exchanges the code, ignores any returned identity, encrypts the refresh token, and upserts `owner_email = st.Principal`. Because `chase_gmail_connections` has only one row per tenant, this overwrites the tenant’s mailbox connection. `/api/gmail/sync` then imports the attacker’s messages as tenant correspondence; the agent processes them and can draft from attacker-controlled content. If live send credentials are later wired to this connection, the tenant would send from the attacker’s mailbox after Owner approval.
- **Impact/trust boundary:** Owner/browser → Core OAuth/Gmail connection boundary; mailbox identity, correspondence integrity, and future send authority. This is a distinct identity-binding defect from P0-01 because the callback performs no Google identity check at all for Gmail.
- **Reproduction evidence/missing proof:** Source confirms the callback never calls `verifyGoogleIDToken`, never compares the Gmail account email with `st.Principal` or `Cfg.OwnerEmail`, and never checks membership. No test exercises `/gmail/callback`; `TestGmailSyncUsesCoreVaultAndOAuthToken` inserts the vault row directly and uses a fake local token server.
- **Why tests missed it:** The only Gmail tests bypass the OAuth callback and directly seed the encrypted connection. There is no test for a different Google account, mismatched email, missing state binding, or connection ownership.
- **Minimum remediation:** Verify the Gmail OAuth token response’s identity/subject matches the authenticated Owner/member and configured mailbox; reject mismatches. Bind OAuth state to an HTTP-only browser cookie/session, require owner role, keep one connection per tenant, and audit connection changes. Add tests for wrong-mailbox rejection and state/cookie mismatch.

## CHASE-P1-03 — Evidence claims are trusted without verifying passage/page content against Box; SOW hash mismatch is ignored

- **Severity:** P1
- **Confidence:** Confirmed (source)
- **Title:** Pinecone-derived and agent-supplied evidence is marked verified using metadata checks only.
- **Location:** `internal/app/service.go:278-356` (`SearchEvidence`); `internal/app/service.go:359-490` (`SubmitProposal`); `internal/domain/rules.go:63-103` (`ValidateEvidence`); `internal/host/api.go:378-447` (`handleAgentDraft`); `internal/app/service.go:420-441` (SOW `BoxVerify`). Live Box/Pinecone details at `internal/providers/live_backends.go:66-92,155-246`.
- **Violated invariant:** Every evidence claim must trace to actual source content and page/section; retrieved Pinecone text is not authoritative until verified against the exact Box source/version/content hash; the current Box file/version/content identity must be verified before relying on evidence.
- **Attack/failure sequence:** A malicious or compromised Pinecone record (possible through P0-02, or through namespace/candidate manipulation) or a prompted agent supplies an `EvidenceRef` with genuine document/Box file/version/hash metadata but fabricated `Passage`, `Page`, or `Section`, and sets `Verified: true`. `SearchEvidence` accepts a candidate if Box returns 2xx with matching file/version and only compares `ContentHash` when the candidate hash is non-empty; it never checks that `cand.Text` appears on `cand.Page`/`cand.Section`, that `DocumentID` belongs to the tenant document map, or that the Box content contains the claimed passage. `ValidateEvidence` checks only the agent-supplied boolean, document-table metadata equality, `Page >= 1`, and non-empty passage. `SubmitProposal` validates the proposal using that same evidence and, separately, only checks that Box returns `Verified` for the governing SOW; it does not compare `box.SHA256` to the SOW document hash. The fabricated “Verified Box evidence” is shown to the Owner and can support a misleading approved message.
- **Impact/trust boundary:** Agent/Pinecone → Core evidence verification boundary; Owner approval integrity; business correctness and promise/customer-dispute trust boundary.
- **Reproduction evidence/missing proof:** Source path confirms the missing content verification. Local fixtures all contain genuine text, so no tampered-passage test exists. `TestValidateEvidenceTenantAndSourceIdentity` tests only metadata mismatch/cross-tenant/empty passage; `TestDemoCorpusStableAndPageAware` only tests fixture metadata. There is no test where a candidate passage differs from Box page content or where Box SHA differs from the recorded hash.
- **Why tests missed it:** The local Box/Pinecone fixtures are constructed from the same `DemoDocuments` text and the local Pinecone candidate carries the exact same text; no adversarial candidate mutates passage/page/hash. The golden path never exercises a malicious retrieval record.
- **Minimum remediation:** Fetch or verify the exact Box version’s extracted page text (or a trusted extraction artifact keyed by Box file/version/hash), verify passage occurrence and page/section mapping, require non-empty matching content hashes, verify tenant document ownership and Box root/descendant membership, and require server-issued evidence IDs rather than trusting `Verified:true` from the agent. Compare SOW `BoxVerify.SHA256` with the registered SOW/document hash. Add adversarial tests for fabricated passage, wrong page/section, hash mismatch, unknown document, and cross-tenant references.

## CHASE-P1-04 — Live Box/Pinecone adapters violate tenant and evidence invariants

- **Severity:** P1
- **Confidence:** Confirmed (source); live provider result `BLOCKED`/`NOT VERIFIED`
- **Title:** Live adapters do not enforce Box tenant root/descendant ownership or preserve page/section/namespace constraints.
- **Location:** `internal/providers/live_backends.go:66-92` (`LiveBoxOps.Verify`), `94-134` (`UploadIndex`), `155-189` (`LivePineconeOps.Upsert`), `191-246` (`Query`); `internal/providers/worker_http.go:151-205` (Pinecone endpoints); `internal/providers/types.go:18-32,47-91`.
- **Violated invariant:** Box verification must be limited to the tenant’s registered root/descendant files and exact file/version/content identity; Pinecone writes/reads must preserve tenant namespace and page/section/chunk metadata and fail closed on malformed provider responses.
- **Attack/failure sequence:** `BoxVerifyRequest` contains no tenant root or folder ID, and `LiveBoxOps.Verify` downloads `/files/{id}/content?version=...` for any caller-supplied file ID, returns `Verified: true` on any 2xx, and computes the hash of the response. A caller holding a provider token for one tenant can therefore probe or verify Box files outside that tenant’s root if file IDs are known or guessed. `UploadIndex` accepts arbitrary `FolderID`, ignores `json.Unmarshal` errors, and can return success with an empty file ID. `LivePineconeOps.Upsert` writes metadata for tenant/document/Box IDs/hash/chunk but omits `page` and `section`; `Query` attempts to read `page` and `section` from hit fields but ignores unmarshal errors and has no tenant metadata filter. `ProviderServer` sets namespace from the request when non-empty and defaults it to the token tenant otherwise, so namespace isolation depends on caller discipline rather than an enforced tenant mapping. Live references can therefore lose page/section (later rejected by `ValidateEvidence` because page is 0) or query malformed results as empty candidates.
- **Impact/trust boundary:** Core → Provider Worker → Box/Pinecone; tenant data isolation, content verification, and page/section evidence provenance.
- **Reproduction evidence/missing proof:** Confirmed by source reading. No live Box/Pinecone credentials exist in this environment; no live request was made (`BLOCKED`/`NOT VERIFIED`). Existing tests cover only `LocalBoxOps`/`LocalPineconeOps` (`TestLocalPineconeQueryMetadata`, provider worker tests) and do not assert Box root ownership, JSON error handling, or page/section round-trip for live adapters.
- **Why tests missed it:** Local Box uses a map keyed by file/version and has no folder/root concept; local Pinecone stores the Go `VectorRecord` directly, including page/section, and does not emulate the live HTTP record format. Tests therefore cannot expose the live metadata omission or missing root checks.
- **Minimum remediation:** Include tenant Box root/folder context in Box verification requests and enforce descendant ownership using Box metadata before downloading content; validate file/version/name/folder/version responses and fail on malformed JSON or empty IDs. Derive Pinecone namespace server-side from authenticated tenant configuration, include and preserve page/section/chunk metadata, filter by tenant metadata, reject malformed query responses, and add contract tests plus live owner-terminal verification.

## CHASE-P1-05 — Durable Flow recovery topology is incomplete: no sweep worker and no-op resume enqueue

- **Severity:** P1
- **Confidence:** Confirmed (source)
- **Title:** Host River wiring lacks `execb.SweepWorker`/periodic sweep and uses a no-op `EnqueueResume`.
- **Location:** `internal/host/host.go:195-199` (`EnqueueResume: func(...) error { return nil }`); `internal/host/host.go:276-320` (River workers and queues); framework reference `runtime/execb/sweep.go:29-47,110-200`, `runtime/execb/flow.go:1389-1416` (`EnqueueResumeFor`), `runtime/execb/taskverbs.go:470-536` (`checkApprovalApply`).
- **Violated invariant:** Durable waits, timers, expired approvals, stuck/crash-orphaned workflows, and resume wakeups must have the framework-provided recovery backstop; a parked workflow must be resumable on expiry and after crashes/restarts.
- **Attack/failure sequence:** Core registers only `FlowWorker` and `t1river.ResumeWorker` on `default`, `execa.QueueFlows`, and `execb.QueueResumes`. It does not construct `execb.NewSweepWorker`, does not register `execb.SweepPeriodicJob`, and never creates the unfenced ops client described by the framework D4 topology. `EnqueueResume` is a no-op rather than `host.EnqueueResumeFor(riverClient)`. A flow parked at the 24-hour approval wait will not receive the framework sweep wakeup for due expiry, and a flow left RUNNING by a crash/restart is not swept for stuck-workflow recovery. The approval remains parked indefinitely; the direct approval API may reject expired attempts, but the durable workflow/UI/terminal state does not transition through the framework expiry path.
- **Impact/trust boundary:** Core durable execution/recovery boundary; reliability and safe completion of the approval/send Flow; auditability of expired/unknown actions. It is also a direct API v3/framework composition deviation.
- **Reproduction evidence/missing proof:** Source confirms no sweep registration and no-op enqueue. Golden test manually polls `miniapp_approval_bindings` and then approves immediately; it has no test for expiry sweep, crash/restart recovery, stuck workflow redrive, or River periodic job registration.
- **Why tests missed it:** All local tests approve promptly while the worker is running and do not inspect River periodic jobs or force a parked flow past its expiry/after a process restart. There is no test asserting `EnqueueResumeFor` behavior or framework sweep wiring.
- **Minimum remediation:** Wire `EnqueueResume: host.EnqueueResumeFor(riverClient)` (after River client construction, using the correct fenced client), register `execb.NewSweepWorker` on the framework-prescribed unfenced ops client/queue, and add `execb.SweepPeriodicJob` with a periodic schedule. Add integration tests for expiry wakeup, stuck-workflow redrive, and restart recovery.

## CHASE-P1-06 — Owner HTTP endpoints bypass API v3 authorization; Stripe checkout is not an API v3 operation

- **Severity:** P1
- **Confidence:** Confirmed (source)
- **Title:** Session-only endpoints expose dashboard/Gmail sync/Stripe directly; Stripe has no registered command or permission enforcement.
- **Location:** `internal/host/api.go:70-90` (routes), `111-127` (`handleDashboard`), `192-204` (`handleGmailSync`), `206-248` (`handleStripeCheckout`); `internal/app/app.go` (no `StripeCheckout` operation registration); `internal/app/types.go:22,31`; `internal/host/seed.go:127` (dead grant); `internal/app/service.go:600-610` (`Service.StripeCheckout`).
- **Violated invariant:** Owner operations must be authorized through the approved API v3 permission/grant path (or an equivalent explicit tenant-member/role check); consequential financial/provider actions must not bypass the governed operation boundary.
- **Attack/failure sequence:** A caller with any valid session cookie calls:
  - `GET /api/dashboard` → reads tenant dashboard/proposal/evidence/messages via `h.Service.Dashboard` with only a session check; no membership/grant check.
  - `POST /api/gmail/sync` → invokes `SyncGmail` directly with only a session check, synchronously reading and storing mailbox content.
  - `POST /api/stripe/checkout` → resolves an invoice/client under session tenant and calls `h.Service.StripeCheckout` directly; no `execa` command, no grant check, no audit/command identity, no explicit owner check. `OpStripeCheckout`/`PermStripeCheckout` are defined and granted in seed but never registered as an API v3 operation.
  Combined with P0-01, an arbitrary verified Google account session can read tenant data, trigger Gmail sync, and initiate Stripe checkout sessions. Even with owner-only login fixed, these endpoints still bypass the framework authorization model and lack explicit role checks.
- **Impact/trust boundary:** Owner/browser → Core HTTP/API v3 authorization boundary; financial checkout initiation and tenant data exposure. Also violates the requirement that browser actions route through Core authorization and that Stripe be a supporting governed operation.
- **Reproduction evidence/missing proof:** Source confirms session-only handlers and absence of `StripeCheckout` command registration. `TestHostBuildSeedAndDashboard` calls `h.Service.Dashboard` directly and `TestGoldenPath...` uses owner session; `TestStripeAndResendLocalDemos` calls `h.Service.Providers.StripeCheckout` directly. No test sends a non-owner/non-member session to these routes or verifies grant denial for `/api/stripe/checkout`.
- **Why tests missed it:** Tests either use an owner session or invoke services directly; they do not assert endpoint permissions, role grants, or that Stripe fails without an approved API v3 grant. There is no test for non-member session behavior.
- **Minimum remediation:** Route dashboard/Gmail sync through registered API v3 Query/Command operations with explicit owner/member checks, or add a centralized explicit owner/role authorization gate to these HTTP handlers. Register Stripe checkout as a governed operation with permission/audit and bind invoice/amount server-side; do not expose direct service calls. Add negative tests for non-owner sessions and revoked/absent grants.

## CHASE-P1-07 — Required live corpus, live seeding, and deployment path do not exist

- **Severity:** P1 (demo-blocking; missing live proof/plan deviation)
- **Confidence:** Confirmed (repository inspection)
- **Title:** Only synthetic 4-document/6-message local fixtures exist; no live Gmail/Box/Pinecone seeding or deploy/provision task.
- **Location:** `internal/evidence/corpus.go:30-64` (`DemoDocuments` four synthetic PDFs), `internal/evidence/corpus.go:107-146` (`DemoMessages` six synthetic messages in three unique threads); `internal/host/seed.go:23-114` (`SeedDemo` writes synthetic documents/messages directly to DB and marks SOW/docs `verified=true`); `Taskfile.yml:58-61` (`core:seed` forces `CHASE_DB_MODE=local`), `78-112` (worker/live-preflight/evidence only); `docs/demo-corpus.md:7-32` (required 12–18 messages/4–6 threads and future live seed task).
- **Violated invariant:** The January 1 golden scenario requires roughly 12–18 realistically delivered Gmail messages across 4–6 threads, including distractors, with real Gmail IDs/thread IDs/timestamps and content, never fabricated Gmail rows in Neon; the four mandatory adversarial cases must be represented. Box/Pinecone provider setup must be real, not synthetic `verified=true` rows.
- **Failure sequence:** Running the only documented seed task (`task core:seed` / `chase-core -seed-demo`) forces local DB mode and inserts synthetic `DemoMessages` and `DemoDocuments` directly. The `corpus:verify` command only prints synthetic metadata (`documents=4 messages=6`). There is no filename/target that delivers messages through controlled Gmail accounts, records real provider IDs/threads/timestamps, uploads/registers the four Box documents, chunks/seeds Pinecone, or provisions Fly/Neon/workers. If `SeedDemo` is invoked directly in live/Neon mode, it has no provider verification guard and marks synthetic docs/SOW verified and writes synthetic Gmail rows, violating the no-fabricated-Gmail-row rule.
- **Impact/trust boundary:** Demo evidence integrity and January 1 live readiness; the provider-backed golden path cannot be reproduced from the repository. The implementation report’s “corpus is ready” claim is not established.
- **Reproduction evidence/missing proof:** `go run ./cmd/chase-core -verify-corpus` prints `corpus documents=4 messages=6`; `DemoMessages` has three unique thread IDs (`thread-001`, `thread-002`, `thread-003`), not four; no live corpus sender/delivery tool or deploy/provision task exists. Live Gmail/Box/Pinecone setup is `BLOCKED`/`NOT VERIFIED`.
- **Why tests missed it:** `TestDemoCorpusStableAndPageAware` asserts only four fixture documents and metadata presence; the golden path uses `SeedDemo`/local fixtures. No test or task measures the required message/thread count or proves provider delivery.
- **Minimum remediation:** Add a guarded live-corpus procedure (separate from local fixtures) that verifies existing state, sends/delivers the approved 12–18 messages across 4–6 threads from controlled accounts, retrieves real Gmail IDs/threads/timestamps, uploads/registers the four Box documents and Pinecone chunks with stable hashes/page mappings, and keeps expected results outside agent context. Add a live-mode guard to `SeedDemo` that refuses to fabricate Gmail rows or mark provider evidence verified. Provide explicit deployment/provisioning documentation/targets without destructive defaults; do not expand scope beyond the approved golden path.

## CHASE-P1-08 — Gmail UNKNOWN outcome is never written to business state, leaving the UI “Running” instead of blocked

- **Severity:** P1
- **Confidence:** Confirmed (source)
- **Title:** `gmail_outcome_unknown` exists only as a synthetic test/dashboard condition; Flow/Effect failures do not update `chase_external_actions` or surface the required Blocked state.
- **Location:** `internal/app/flow.go:118-154` (`chaseApprovalFlowHandler` Effect and record_send_result); `internal/app/service.go:142-155` (`Dashboard` checks `ActionUnknown`); `internal/app/service.go:556-570` (`RecordGmailResult` unused by Flow); `internal/host/adversarial_test.go:267-282` (raw DB insert of `ActionUnknown`); `internal/host/ui/index.html:54-61` (blocked fallback string); `internal/providers/gmail.go:98-136` (`Reconcile`).
- **Violated invariant:** Gmail send outcome `UNKNOWN` must never be blindly retried, must be persisted as unknown, and must be surfaced as the sixth explicit Blocked reason; actual execution events must drive the Running view.
- **Attack/failure sequence:** `apply_approval` pre-inserts `chase_external_actions` with `status='pending', effect_id=''`. The Flow then calls `sdk.Effect`. If the provider call times out or returns an ambiguous result (possible after Gmail accepted the send), the framework may hold/retry/reconcile; CHASE has no handler branch that writes `status='unknown'` to `chase_external_actions` or adds a blocked run event/audit. `RecordGmailResult` only records applied results and is never called by the Flow. Because the action remains `pending`, `Service.Dashboard` at `service.go:152-155` returns `UIState: "running"` forever; the UI polls every second and never displays “Gmail send outcome UNKNOWN — do not retry automatically.” The only test for this reason manually inserts `ActionUnknown` directly into PostgreSQL.
- **Impact/trust boundary:** Core → Gmail Effect → Dashboard/UI; duplicate-send safety, Owner decision visibility, and the required six blocked reasons. Unknown outcomes can leave the Owner with a misleading Running state and no durable prompt to avoid duplicate sending.
- **Reproduction evidence/missing proof:** Grep shows no production code writes `domain.ActionUnknown`; only the adversarial test does. The Flow has no handling for held/unknown Effect exception or `Reconcile` result; `RecordGmailResult` has no call sites. Live Gmail is `BLOCKED`, and no simulated timeout/unknown integration test exists.
- **Why tests missed it:** The golden path only exercises local success; the duplicate-approval checks are after success; the only unknown test fabricates the DB row rather than producing an unknown Effect through the Flow/FX machinery. There is no test for timeout after provider acceptance, held workflow, or UI blocked state driven by actual execution.
- **Minimum remediation:** Handle the framework’s unknown/held effect outcome in the Flow or a dedicated recovery path, persist `ActionUnknown` plus audit/run event and `gmail_outcome_unknown` blocked reason, prevent automatic retry, and use `Reconcile` (with authenticated Gmail lookup) to resolve or keep unknown. Add integration tests that simulate ambiguous provider failure and assert UI state/no duplicate call.

---

# C. Full findings register

## All findings, prioritized and deduplicated

| ID | Sev | Confidence | Title | Location | Status / evidence |
|---|---|---|---|---|---|
| CHASE-P0-01 | P0 | Confirmed | Any verified Google account gets 24h tenant session | `internal/host/auth.go:64-82,117-186` | Confirmed source; OAuth live `NOT VERIFIED` |
| CHASE-P0-02 | P0 | Confirmed | Shared symmetric service-token secret enables cross-boundary token forgery | `internal/security/service_token.go:23-95`; worker/agent mains | Confirmed source |
| CHASE-P1-01 | P1 | Confirmed | Live Gmail send has no Authorization/credential binding | `internal/host/host.go:261-274,332-342`; `internal/providers/gmail.go:38-69` | Confirmed source; live `BLOCKED` |
| CHASE-P1-02 | P1 | Confirmed | Gmail OAuth callback binds arbitrary mailbox/account | `internal/host/auth.go:196-260` | Confirmed source; OAuth live `BLOCKED` |
| CHASE-P1-03 | P1 | Confirmed | Evidence passage/page and SOW hash not verified against Box | `internal/app/service.go:278-490`; `internal/domain/rules.go:63-103` | Confirmed source |
| CHASE-P1-04 | P1 | Confirmed | Live Box/Pinecone adapters violate tenant/root/page/namespace invariants | `internal/providers/live_backends.go:66-92,94-134,155-246`; `worker_http.go:151-205` | Confirmed source; live `BLOCKED` |
| CHASE-P1-05 | P1 | Confirmed | Missing sweep worker/periodic job; no-op `EnqueueResume` | `internal/host/host.go:195-199,276-320`; framework `execb/sweep.go` | Confirmed source |
| CHASE-P1-06 | P1 | Confirmed | Session-only owner endpoints bypass API v3; Stripe direct service call | `internal/host/api.go:111-127,192-248`; `internal/app/types.go:22,31` | Confirmed source |
| CHASE-P1-07 | P1 | Confirmed | Required live corpus/seeding/deployment path absent; only synthetic 4 docs/6 msgs | `internal/evidence/corpus.go:30-146`; `host/seed.go:23-114`; `Taskfile.yml:58-61` | Repository evidence; live `NOT VERIFIED` |
| CHASE-P1-08 | P1 | Confirmed | Gmail UNKNOWN never persisted/surfaced from real Flow outcome | `internal/app/flow.go:118-154`; `internal/app/service.go:142-155,556-570` | Confirmed source; test fabricates DB row |
| CHASE-P2-01 | P2 | Confirmed | Flow/approval raw SQL ignores return/RowsAffected; unused helpers; missing unknown/audit handling | `internal/app/flow.go:40-154`; `internal/app/app.go:113-190`; `internal/app/service.go:493-570`; `store/repository.go:457-522` | Confirmed source/robustness defect; framework revalidation limits direct exploit |
| CHASE-P2-02 | P2 | Confirmed | Gmail read path not wired into agent context; empty/disconnected mailbox does not block; UI lacks sync | `internal/host/host.go:206-240`; `internal/app/service.go:242-259`; `api.go:192-204`; `ui/index.html` | Confirmed source |
| CHASE-P2-03 | P2 | Confirmed | Notification Worker accepts arbitrary recipient/subject/body; no approved-template enforcement | `internal/providers/worker_http.go:247-271`; `live_backends.go:322-345`; `api.go:603-608` | Confirmed source; coupled to P0-02 |
| CHASE-P2-04 | P2 | Confirmed | Inference Worker has no strict output schema/size bounds and silently fabricates fallback body | `internal/providers/live_backends.go:369-410`; `worker_http.go:282-311`; `api.go:437-447` | Confirmed source |
| CHASE-P2-05 | P2 | Confirmed | Stripe checkout ignores invoice/amount/plan binding; fixed price; webhook does not update payment state | `internal/providers/live_backends.go:251-303`; `host/api.go:206-248,515-557`; `app/service.go:600-610` | Confirmed source; live `BLOCKED` |
| CHASE-P2-06 | P2 | Confirmed | Webhooks trust metadata/fallback tenant IDs without tenant existence/binding checks | `internal/host/api.go:526-601` | Confirmed source |
| CHASE-P2-07 | P2 | Confirmed missing artifact/proof | No `miniapp.json`, admission annotations, or admission target found | repository scan; `Taskfile.yml`; `internal/app/flow.go` / `providers` imports | `NOT VERIFIED` / plan deviation |
| CHASE-P2-08 | P2 | Confirmed | Schema lacks FK/tenant-consistency constraints; RLS proof only invoices/custom role | `internal/store/migrations/000001_chase_core.up.sql:4-256,257-294`; `host/adversarial_test.go:109-185`; `golden_test.go:50-65,67-212` | Confirmed test/schema gap |
| CHASE-P3-01 | P3 | Confirmed | Session-only JSON decoders accept empty/trailing JSON and can default requests | `internal/host/api.go:40-54`; `internal/providers/worker_http.go:45-66` | Confirmed source |
| CHASE-P3-02 | P3 | Confirmed | Gmail `To:` header is not sanitized while Subject/Message-ID are | `internal/providers/gmail.go:53-58` | Confirmed defense gap |
| CHASE-P3-03 | P3 | Confirmed | Test coverage gaps: no app/store/cmd tests; UI static only; no OAuth/authz/browser/unknown integration; 31 not 36 DB tests | repository tests; `/tmp/opencode/chase-testdb.log`; `host/ui_test.go:8-38` | Confirmed test gap |
| CHASE-P3-04 | P3 | Confirmed | `AddRunEvent` non-atomic `max(seq)+1`; escalation ignores status-update errors | `internal/store/repository.go:291-296`; `internal/app/service.go:588-593` | Confirmed reliability defect |
| CHASE-P3-05 | P3 | Confirmed | No explicit CSRF token/Origin check on mutation endpoints; logout is GET; no CSP | `internal/host/ui/index.html:65-70`; `internal/host/auth.go:188-194`; framework `httpbound.go:128-135` | Confirmed defense gap; SameSite Strict mitigates |

## Detailed P2/P3 findings

### CHASE-P2-01 — Flow/approval application and recording are not defensively checked
- **Severity/confidence:** P2 / confirmed.
- **Location:** `internal/app/flow.go:40-76` (`BindApproval` uses `context.Background()`), `80-154` (`chaseApprovalFlowHandler`); `internal/app/app.go:113-132,142-190`; `internal/app/service.go:493-551` (`ApplyApprovalForWriter` unused), `557-570` (`RecordGmailResult` unused); `internal/store/repository.go:457-522`.
- **Invariant:** The applying transaction should use server-revalidated subject values, check every status transition, write one exact action/receipt/audit, and remain safe across retries/restart/decoded Effect results.
- **Failure sequence:** The handler ignores the returned value from `sdk.TxApprovalAs`, executes raw `UPDATE`/`INSERT ... ON CONFLICT DO NOTHING` statements without checking `RowsAffected`, pre-inserts an external action with blank `effect_id`, and does not add an audit record or a failure/unknown transition. The framework `checkApprovalApply` currently revalidates the accepted approval before this handler, which limits a direct approval bypass, but a crash/failed Effect or a silent 0-row update leaves inconsistent action/receipt state without a loud error. `BindApproval` uses a background context, ignoring cancellation/deadline propagation.
- **Evidence/missing proof:** Source confirms unused helper paths and unchecked updates; golden test covers only success and post-success duplicate/conflict, not RowsAffected failure or crash recovery.
- **Why tests missed:** No fault-injection, concurrent status change, tick-after-effect-crash, or audit assertion tests exist; framework checks are assumed sufficient and not tested through CHASE’s handler.
- **Minimum remediation:** Use `ApplyApprovalForWriter`/`RecordGmailResult` or equivalent single-transaction logic, check all RowsAffected and errors, use the transaction/worker context, avoid blank effect IDs where possible, and add explicit unknown/failed/audit handling and replay/crash tests.

### CHASE-P2-02 — Agent context uses tenant-wide mailbox data and Gmail fallback is not wired
- **Severity/confidence:** P2 / confirmed.
- **Location:** `internal/host/host.go:206-240` (`NewService` assigned but `svc.Gmail` is never set); `internal/app/service.go:242-259` (`AgentContext` lists latest 25 tenant messages and only calls `s.Gmail` if non-nil); `internal/host/api.go:192-204` (`/api/gmail/sync`); `internal/host/ui/index.html:100-174` (no Gmail connect/sync control).
- **Invariant:** A run must receive bounded correspondence relevant to its invoice/client; missing or disconnected Gmail authorization must be represented as a real blocked state, not silently treated as empty correspondence.
- **Failure sequence:** If no database Gmail rows exist, `AgentContext` sees `s.Gmail == nil` and returns an empty message list rather than failing closed/blocked. `Dashboard` only blocks on connection status `expired`/`revoked`, not `disconnected` or empty. `/api/gmail/sync` exists as a manual endpoint but the embedded UI has no control for it, and `Service.Gmail` is never wired to `HTTPGmailReader`. In a multi-client tenant, `ListGmailMessages` returns the latest tenant-wide messages regardless of client/thread/invoice.
- **Evidence/missing proof:** Source confirms missing assignment; local tests seed synthetic `chase_gmail_messages` directly or call `SyncGmail` directly (`gmail_test.go:16-70`); no browser or end-to-end Gmail retrieval test.
- **Why tests missed:** The golden path relies on `SeedDemo` synthetic messages, and `TestGmailSyncUsesCoreVaultAndOAuthToken` calls `SyncGmail` directly rather than exercising UI/agent flow.
- **Minimum remediation:** Wire the Gmail reader or require explicit sync state, fail closed/disconnected-block when Gmail is required, scope correspondence to the case/threads, and add UI/API flow tests for missing/expired/synced mailbox states.

### CHASE-P2-03 — Notification Worker does not enforce approved template or recipient
- **Severity/confidence:** P2 / confirmed (impact amplified by P0-02).
- **Location:** `internal/providers/worker_http.go:247-271` (`NotificationServer`), `internal/providers/live_backends.go:322-345` (`LiveResendOps.SendApprovalNeeded`), `internal/host/api.go:603-608` (`appNotificationRequest`).
- **Invariant:** Notification Worker sends only Core-authorized approval-needed notifications using approved templates and cannot send customer collection messages or arbitrary recipients/content.
- **Failure sequence:** The worker verifies only token audience/tenant and caller tenant mismatch, then forwards caller-supplied `To`, `Subject`, and `Text` directly to Resend. `Kind` is not validated and the worker has no fixed template or owner-allowlist enforcement. Any holder of the shared token (or compromised Core) can send arbitrary mail from the configured Resend sender. Even after token separation, the endpoint contract does not fail closed on unknown kind/template.
- **Evidence/missing proof:** Source confirms no template validation; local test only sends the fixed helper via local in-memory Resend. Live Resend `BLOCKED`/`NOT VERIFIED`.
- **Why tests missed:** `TestStripeAndResendLocalDemos` calls only `appNotificationRequest` through local backend and does not test arbitrary recipient/kind or inspect worker validation.
- **Minimum remediation:** Make the notification request a closed schema, enforce `Kind == approval-needed`, construct subject/body server-side from an approved template, resolve/validate recipient against tenant owner/config, reject unknown fields/extra content, and add negative tests.

### CHASE-P2-04 — Inference Worker lacks strict schema, size/token bounds, and fail-closed output
- **Severity/confidence:** P2 / confirmed.
- **Location:** `internal/providers/live_backends.go:369-410` (`LiveInferenceOps.Infer`); `internal/providers/worker_http.go:282-311` (`InferenceServer`); `internal/host/api.go:437-447` (`handleAgentDraft`).
- **Invariant:** Inference Worker must enforce strict output schemas, size/token bounds, and untrusted-output handling; malformed model output must not become a fabricated default response.
- **Failure sequence:** The worker forwards a prompt with no prompt token/size limit beyond the HTTP body cap, and `LiveInferenceOps` treats any response whose JSON lacks subject/body (or fails JSON parsing) as a successful `InferenceResponse` with fixed `Subject: "Re: Invoice dispute"` and `Body: content`. There is no strict schema validation, max output length, required-field enforcement, or rejection of malformed output in Core. A malicious model response or prompt-injected correspondence can produce unintended draft content; Core stores it only through the normal proposal path, but the worker contract and safe fail-closed requirement are not met.
- **Evidence/missing proof:** Source confirms fallback; only `LocalInferenceOps` deterministic output is tested. Live model `BLOCKED`/`NOT VERIFIED`.
- **Why tests missed:** Local inference always returns valid structured JSON; no tests send malformed/oversized/unknown-schema model output or inspect worker bounds.
- **Minimum remediation:** Define a strict closed response schema, enforce max prompt/output/token bounds, reject malformed JSON/missing fields with a typed error instead of defaulting, preserve untrusted-content handling, validate again in Core, and add malformed/oversize adversarial tests.

### CHASE-P2-05 — Stripe demo is not bound to invoice/amount/payment state
- **Severity/confidence:** P2 / confirmed; live `BLOCKED`.
- **Location:** `internal/providers/live_backends.go:251-303` (`LiveStripeOps.CreateCheckout`); `internal/host/api.go:206-248` (`handleStripeCheckout`), `515-557` (`handleStripeWebhook`); `internal/app/service.go:600-610`.
- **Invariant:** Stripe checkout must be a tenant/invoice-scoped supporting demonstration; payment/collection states remain distinct; a payment claim in email never marks paid, and authoritative provider events must be mapped correctly.
- **Failure sequence:** `LiveStripeOps` ignores `req.Plan` and creates a fixed-price subscription checkout with configured `PriceID`, generic success/cancel URLs, and only `customer_email`/tenant metadata. The HTTP handler supplies only `clientEmail` and `plan`; there is no invoice ID, amount, currency, or invoice-to-checkout mapping. The webhook verifies Stripe signature and stores event/audit only; no path updates `payment_state` from an authoritative Stripe payment event or verifies the event amount/invoice/session. The local test simply asserts a fake checkout session ID.
- **Evidence/missing proof:** Source confirms fixed price/no invoice binding/no payment state update; live Stripe not run.
- **Why tests missed:** `TestStripeAndResendLocalDemos` uses `LocalStripeOps` and does not check invoice binding, amount, payment state, or webhook mapping; `TestWebhookSignaturesAndDedupe` only tests signature/dedupe.
- **Minimum remediation:** Make checkout invoice-scoped with server-resolved amount/currency/plan-to-price mapping and persist checkout session/intent linkage; validate webhook event type/session/amount/currency/tenant before applying; define the explicit authoritative payment-state transition separately from collection state; add end-to-end test-mode verification.

### CHASE-P2-06 — Webhook tenant selection trusts caller metadata and has a demo-tenant fallback
- **Severity/confidence:** P2 / confirmed.
- **Location:** `internal/host/api.go:526-601` (`handleStripeWebhook`, `handleResendWebhook`); `internal/store/migrations/000001_chase_core.up.sql:217-231` (event tables no tenant FK).
- **Invariant:** Webhook events must be attributable to a known tenant/resource by verified provider data; missing or inconsistent tenant data must fail closed.
- **Failure sequence:** After signature verification, Stripe webhook reads `data.object.metadata.tenant_id` and uses that raw string as both RLS tenant and audit tenant without verifying the tenant exists or that the event matches a known checkout/invoice. Resend webhook uses `data.tenant_id` if present and otherwise falls back to `h.Cfg.TenantID` (the demo tenant), so tenantless events land in the demo tenant. Schema has no tenant FK to reject unknown tenant strings.
- **Evidence/missing proof:** Source confirms; `TestWebhookSignaturesAndDedupe` uses the demo tenant and valid signatures only; no unknown-tenant/fallback-negative tests. Live webhooks `BLOCKED`/`NOT VERIFIED`.
- **Why tests missed:** Tests do not send signed events with missing/foreign metadata or verify tenant lookup/failure behavior.
- **Minimum remediation:** Resolve tenant from verified provider object/session linkage, verify tenant exists and event belongs to a known checkout/notification, reject missing Resend tenant or map via known email ID, add FK/validation, and add negative tests.

### CHASE-P2-07 — No admission manifest or `miniapp.json` in CHASE
- **Severity/confidence:** P2 / confirmed missing artifact; admission behavior `NOT VERIFIED`.
- **Location:** repository scan (`find . -name miniapp.json` found none); `internal/app/flow.go`, `internal/host/host.go`, `internal/providers`; `Taskfile.yml:1-131`.
- **Invariant:** Per review scope, admission annotations/allow-lists and `miniapp.json` must be present and match source imports if the deployment/admission gate requires them.
- **Failure/impact:** No manifest or `// admit:allow` annotations were found and no Taskfile admission/import-boundary check exists. If Miniapp Studio deployment/admission requires these, deployment is blocked; import-boundary compliance is unverified. This is a plan/framework-integration gap, not proof that local compilation fails.
- **Minimum remediation:** Establish the actual Miniapp Studio admission requirement for this Go-native miniapp; add the required manifest/annotations/allow-lists, add a safe local admission check target, and record the result.

### CHASE-P2-08 — Schema has no tenant-consistent foreign keys; RLS test coverage is partial and uses different roles
- **Severity/confidence:** P2 / confirmed schema/test gap.
- **Location:** `internal/store/migrations/000001_chase_core.up.sql:4-256` (no `REFERENCES`/composite tenant constraints), `257-294` (RLS policies on 17 tables plus tenants/memberships), `296-302` (`chase_tenant_exists` public boolean probe); `internal/host/adversarial_test.go:109-185` (only `chase_invoices`, custom `chase_app_test` role); `internal/host/golden_test.go:50-65,67-212` (test resets schemas; owner/superuser pool); `host/seed.go:44-48` membership row never consulted by auth.
- **Invariant:** Tenant-owned tables must enforce tenant equality relationships and forced RLS; tests must exercise the deployment DB role across all tenant-owned tables.
- **Failure/impact:** Missing FKs/composite constraints allow stale/cross-referenced rows if an application path writes inconsistent tenant IDs; RLS tests would not catch a missing policy on another table. `chase_tenant_exists` intentionally exposes only existence, but no full schema/RLS matrix test exists; golden tests run with the owner/superuser test pool rather than an app role.
- **Evidence/missing proof:** Source confirms no FKs; test source confirms only invoices/custom role; no live Neon role-privilege proof.
- **Minimum remediation:** Add composite tenant-owned foreign keys/tenant consistency constraints, test RLS for every tenant table with `NOBYPASSRLS` app role, add guards against destructive schema resets on non-disposable DBs, and verify actual Neon roles.

### CHASE-P3-01 — Empty and trailing JSON accepted
- **Location:** `internal/host/api.go:40-54`; `internal/providers/worker_http.go:45-66`.
- **Invariant:** Mutating endpoints should require a syntactically complete JSON body; ambiguous input should not trigger defaults.
- **Failure/impact:** `decodeJSON` returns nil for an empty body and does not check for trailing tokens; `decodeBounded` also does not check for trailing tokens. For example, an empty body to `/api/stripe/checkout` falls through to the primary invoice path. No direct privilege bypass was established, but input ambiguity increases accidental/default action risk.
- **Evidence/missing proof:** Source confirmed; no tests for empty/trailing bodies.
- **Minimum remediation:** Require a non-empty object where fields are mandatory, decode with `io.EOF` trailing check, reject empty/unknown input, and add decoder tests.

### CHASE-P3-02 — Gmail `To:` header unsanitized
- **Location:** `internal/providers/gmail.go:53-58`.
- **Invariant:** MIME headers must be constructed from validated/sanitized values; CR/LF must not inject additional headers.
- **Failure/impact:** `Subject` and `Message-ID` use `sanitizeHeader`, but `To` is concatenated directly. Recipient validation occurs in `domain.ApprovalPayload.Validate` using `net/mail.ParseAddress`, which reduces exploitability, but the capability itself lacks defense-in-depth for future callers or compromised client data.
- **Evidence/missing proof:** Source confirmed; no header-injection test on capability.
- **Minimum remediation:** Validate recipient with a strict mailbox parser and reject CR/LF/control characters in the capability; sanitize/construct headers via `net/textproto` or equivalent; add tests.

### CHASE-P3-03 — Test coverage and report-accuracy gaps
- **Location:** `internal/app`, `internal/store`, `cmd/*` have no test files; `internal/host/ui_test.go:8-38` is static string assertions only; `internal/host/golden_test.go` uses local doubles; `internal/providers/worker_test.go` local only; `/tmp/opencode/chase-testdb.log` has 31 top-level PASS, not 36.
- **Invariant:** Critical boundary/auth/live-adapter behavior must have independent tests; report claims must match evidence.
- **Impact/evidence:** No tests for login/OAuth callbacks, membership denial, CSRF, browser/JS XSS behavior, Gmail send auth header, Gmail unknown outcome, live Box/Pinecone contract, real worker key separation, or full-table RLS. Passing local tests cannot validate live readiness. Implementation report claims of “36 integration tests,” “golden path end-to-end,” “Gmail Effect succeeds,” and “corpus is ready” are not supported by the executed/local evidence.
- **Why tests missed:** Most host tests invoke services directly or use owner sessions/local fixtures; UI test only checks strings.
- **Minimum remediation:** Add targeted negative/integration tests for each P0/P1/P2 boundary and a browser test for UI XSS/CSRF/state behavior; report actual test counts and live gates explicitly.

### CHASE-P3-04 — Non-atomic event sequence and ignored escalation status updates
- **Location:** `internal/store/repository.go:291-296` (`AddRunEvent` uses `max(seq)+1`); `internal/app/service.go:588-593` (`Escalate` ignores `SetProposalStatus`/`SetApprovalStatus` errors).
- **Invariant:** Execution events must have stable monotonic unique sequence numbers; escalation must reliably update related proposal/approval state or fail loudly.
- **Failure/impact:** Concurrent `AddRunEvent` calls can race on the same next `seq`, causing primary-key conflicts and failed progress writes. Escalation can silently leave pending proposal/approval status inconsistent if updates fail or affect zero rows. Direct framework approval revalidation still protects send in the normal path, but audit/state consistency is weakened.
- **Evidence/missing proof:** Source confirmed; tests are serial and do not assert escalation status rows or concurrent event insertion.
- **Minimum remediation:** Derive/allocate event sequence atomically (row lock/sequence/insert-on-conflict retry), check update errors/RowsAffected in `Escalate`, and add concurrent and failure-path tests.

### CHASE-P3-05 — Explicit CSRF/Origin protection and GET logout
- **Location:** `internal/host/ui/index.html:65-70` (`post` sends only `Content-Type`; no CSRF token/Origin check); `internal/host/auth.go:188-194` (`GET /auth/logout` mutates session); `t1/httpbound/httpbound.go:128-135` (security headers lack CSP; inline script present).
- **Invariant:** State-changing browser endpoints should be protected against cross-site request forgery/origin misuse; logout should not be a safe GET state transition.
- **Failure/impact:** The framework cookie is `HttpOnly`, `Secure`, `SameSite=Strict`, which materially mitigates ordinary cross-site cookie-bearing POSTs, so this is not a confirmed exploit in modern browsers. There is no explicit CSRF token/Origin/Host validation, logout is GET, and no CSP is set for the inline script.
- **Evidence/missing proof:** Source confirmed; no CSRF/browser tests. SameSite Strict reduces but does not replace explicit defense.
- **Minimum remediation:** Add explicit Origin/CSRF checks or token for mutation endpoints, change logout to POST, consider CSP/nonce for inline script, and add browser/security tests.

---

# D. Trust-boundary attack matrix

| Boundary | What was tested / inspected | Result |
|---|---|---|
| Owner/browser → Core | Source inspection of `/api/dashboard`, `/api/run-agent`, `/api/approve`, `/api/reject`, `/api/escalate`, `/api/gmail/sync`, `/api/stripe/checkout`, auth routes, UI fetch calls; local HTTP owner-session tests; no browser tests. | **FAIL.** Any Google account gets a tenant session (P0-01); dashboard/Gmail sync/Stripe are session-only and Stripe bypasses API v3 (P1-06); no CSRF token/Origin check (P3-05); UI static test only. API v3 commands for approvals/run/escalate do use grants for the configured Owner principal. |
| Core → Neon | Migrations/RLS source review; PG18 test suite; `TestTenantRLSIsolation` custom role on `chase_invoices`; golden tests use owner/superuser and reset schemas; no live Neon. | **FAIL / NOT VERIFIED for live.** Forced RLS policies exist for 17 tenant tables plus tenants/memberships, and local custom-role invoice isolation passes. But no full-table app-role test, no FK/tenant constraints, and no live Neon role/migration proof (P2-08). |
| Core → Personal Agent | Long-poll/lease/redelivery, expired/wrong-audience token tests; source token signing/verification. | **FAIL.** Local happy-path redelivery works, but shared symmetric secret/agent self-signing permits token forgery across audiences/tenants (P0-02). Live Fly network `BLOCKED`. |
| Personal Agent → Core | `TestRole2ALongPollReconnectAndRedelivery`, golden path, adversarial missing-evidence test; source proposal/evidence validation. | **FAIL.** Run-scoped token and proposal checks work in the local harness, but shared-secret forgery crosses tenant/identity boundaries (P0-02), and evidence refs can carry fabricated passages (P1-03). Live Agent Sprite `BLOCKED`. |
| Core → Provider Worker | Provider Worker unit tests for bogus/wrong-audience tokens and body-vs-token tenant mismatch; source endpoint handlers; local httptest provider server. | **FAIL.** Body-vs-token mismatch is rejected, but all components share one secret with no operation/role scopes (P0-02). Live worker/network `BLOCKED`. |
| Core → Notification Worker | `TestStripeAndResendLocalDemos` fixed template via local in-memory backend; source handler. | **FAIL / PARTIAL.** Core sends only fixed approval-needed template in current call site, but worker accepts arbitrary `To`/`Subject`/`Text` and `Kind`, has no approved-template enforcement (P2-03), and shares token secret (P0-02). Live Resend `BLOCKED`. |
| Core → Inference Worker | `TestGoldenPath...` local inference; source `InferenceServer`/`LiveInferenceOps`. | **FAIL / PARTIAL.** Local deterministic flow works, but no strict schema/size bounds and malformed model output becomes fabricated default body (P2-04); shared token secret (P0-02). Live model `BLOCKED`. |
| Core → Gmail | Golden path/local Gmail double; `TestGmailCapabilityCallAndClassify`; `TestGmailSyncUsesCoreVaultAndOAuthToken`; source Gmail capability/OAuth/vault wiring. | **FAIL / BLOCKED.** Local double accepts unauthenticated POST; live send has no Authorization/credential binding (P1-01); Gmail callback binds arbitrary mailbox (P1-02); real unknown outcome is not surfaced (P1-08). Live Gmail `BLOCKED`/`NOT VERIFIED`. |
| Provider Worker → Box/Pinecone/Stripe | Local Box/Pinecone/Stripe fixtures and provider unit tests; source live adapters. | **FAIL / NOT VERIFIED.** Local fixtures pass metadata tests. Live Box lacks tenant root/descendant enforcement; live Pinecone loses page/section metadata and has weak namespace/filter/error handling (P1-04); live Stripe is fixed-price/no invoice binding (P2-05). No live provider credentials. |
| Notification Worker → Resend | Local in-memory Resend test; source live adapter. | **PARTIAL / BLOCKED.** Local fixed-template send succeeds. Live adapter sends caller-supplied subject/text to caller recipient; no template/recipient enforcement (P2-03). Live `BLOCKED`. |
| Other tenant → tenant-owned resources | `TestTenantRLSIsolation` (custom role, invoices only); worker cross-tenant body mismatch test; source RLS/token code. | **CONDITIONAL / FAIL.** Basic RLS invoice isolation passes for the tested custom role; full-table RLS is untested, shared token secret lets any worker forge any tenant token, and live Box/Pinecone namespace/root checks are missing (P0-02, P1-04, P2-08). Multi-tenant live proof absent. |

---

# E. Requirement/evidence matrix

| Approved requirement / critical invariant | Relevant implementation | Source file/function | Independent verification performed | Evidence/status |
|---|---|---|---|---|
| Role 2a proposes only; Core owns authority and state | Agent long-poll client; Core commands/proposal service | `internal/agent/client.go`; `internal/host/api.go:275-513`; `internal/app/app.go` | Source review; `TestRole2ALongPollReconnectAndRedelivery`; golden path | **PASS locally** for role separation; **FAIL** token forgery P0-02; live `BLOCKED` |
| Owner authentication maps to tenant membership | Google OIDC login/callback; session store | `internal/host/auth.go:64-186`; `internal/store/session_store.go` | Source review; no OAuth/membership test | **FAIL** P0-01; live `BLOCKED` |
| API v3 Query/Command/Flow registration and grants | `sdk.Query`, `sdk.Command`, `sdk.Flow`, `execb` host, `execa` | `internal/app/app.go`; `internal/app/flow.go`; `internal/host/host.go:162-320` | Source review; `TestHostBuildSeedAndDashboard`; golden path | **FAIL** API v3 coverage incomplete: direct HTTP endpoints and Stripe bypass (P1-06); **PASS** Flow/approval registration locally |
| Durable approval Flow replay and exact-payload checks | `sdk.Approval`, `Wait`, `TxApprovalAs`, `Effect`; framework `checkApprovalApply` | `internal/app/flow.go:18-154`; `internal/app/app.go:138-190`; framework `execb/taskverbs.go:470-536` | Source review; golden success/duplicate/conflict; no crash/expiry test | **PARTIAL/CONDITIONAL:** framework revalidation exists; CHASE handler robustness gaps P2-01 and unknown outcome P1-08; missing sweep P1-05 |
| Flow parked waits expire and recover after restart/stuck | River Flow/Resume workers + sweep topology | `internal/host/host.go:195-199,276-320` | Source review; no expiry/restart test | **FAIL** P1-05 (no sweep/periodic; no-op EnqueueResume) |
| Approval exact recipient/subject/body and canonical digest | `domain.ApprovalPayloadFor`, `ComputeApprovalDigest`, dashboard/UI | `internal/domain/rules.go:142-250`; `internal/app/service.go:442-490`; `internal/host/ui/index.html:145-160` | Domain tests; golden digest assertion; source review | **PASS** local exact payload/digest; mutation/invalidation engine path **PARTIAL** (P2-01/P3-03 test gap) |
| Approval payload mutation invalidates prior approval | Dashboard digest check; framework revalidation | `internal/app/service.go:168-188`; `internal/domain/rules.go:225-250`; framework `deliver.go`/`taskverbs.go` | Source review; adversarial synthetic dashboard test; no live Flow drift test | **PARTIAL/FAIL test proof** (P1-03/P2-01/P3-03); live `BLOCKED` |
| Escalation requires reason, pauses, sends nothing, no approval | `Service.Escalate`, `PauseInvoice`, UI escalate | `internal/app/service.go:572-598`; `internal/app/app.go:178-203`; `internal/domain/rules.go:261-273` | Domain test; adversarial dashboard pause test; no API send/race test | **PARTIAL**; P3-04 ignored status updates; live `BLOCKED` |
| Gmail exact approved send executes with authorized credential | Gmail Flow Effect, vault, Gmail capability | `internal/app/flow.go:113-154`; `internal/host/host.go:261-274,332-342`; `internal/providers/gmail.go:38-96` | Source review; local golden/local double; no auth-header test; no live OAuth | **FAIL / BLOCKED** P1-01; golden local-only |
| Gmail OAuth mailbox identity is Owner-bound | OIDC + Gmail OAuth callbacks | `internal/host/auth.go:196-260` | Source review; no callback test | **FAIL** P1-02; live `BLOCKED` |
| Gmail unknown outcome blocks and does not retry blindly | Flow Effect outcome, dashboard blocked reason, UI | `internal/app/flow.go:118-154`; `internal/app/service.go:142-155`; `internal/host/ui/index.html:54-61` | Source review; synthetic DB test only | **FAIL** P1-08; live `BLOCKED` |
| Gmail read retrieval bounded/provider-backed | Vault token refresh; `HTTPGmailReader`; `/api/gmail/sync`; AgentContext | `internal/host/gmail.go:21-115`; `internal/app/service.go:242-259`; `internal/host/api.go:192-204` | Source review; `TestGmailSyncUsesCoreVaultAndOAuthToken` local fake; no live | **PARTIAL/FAIL** P2-02; live `BLOCKED` |
| Evidence source content/page/section verified against Box | Pinecone search, Box verify, domain evidence validation, proposal submit | `internal/app/service.go:278-490`; `internal/domain/rules.go:63-103`; `internal/providers/live_backends.go:66-92,155-246` | Source review; local corpus tests; no tampered passage/page/hash test | **FAIL** P1-03/P1-04; live `BLOCKED` |
| Exactly one governing SOW; effective dates; fail closed | `ResolveGoverningSOW`; proposal submission | `internal/domain/rules.go:36-61`; `internal/app/service.go:420-441` | `TestResolveGoverningSOWSingleMatch/FailClosed`; golden path; source review | **PASS** local domain resolution; **PARTIAL** SOW Box hash mismatch P1-03; live `BLOCKED` |
| Payment claims never mark invoice paid; payment/collection distinct | Domain function, seed/invoice states; webhook handling | `internal/domain/rules.go:252-259`; `internal/store/migrations/...:30-44`; `internal/host/adversarial_test.go:297-324` | Test inserts email claim and asserts unpaid; source review | **PASS** for tested email-claim path; **FAIL/PARTIAL** Stripe payment-state binding P2-05 |
| Box/Pinecone tenant isolation and deterministic evidence indexing | Box/Pinecone request contracts, local fixtures, live adapters | `internal/providers/live_backends.go`; `internal/providers/local_backends.go`; `internal/evidence/corpus.go` | `TestLocalPineconeQueryMetadata`; local corpus metadata test; source review | **FAIL/partial** P1-04 live invariants; live `BLOCKED` |
| Stripe supporting demo and webhook signature/dedupe | Stripe checkout/webhook, signature verifier | `internal/host/api.go:206-248,515-557`; `internal/providers/webhooks.go`; `live_backends.go:251-303` | Local Stripe test; `TestStripeSignatureVerify`; webhook dedupe test | **PARTIAL** signature/dedupe local **PASS**; invoice/payment binding **FAIL** P2-05; live `BLOCKED` |
| Resend notification is constrained to approved template; webhook signature/dedupe | Notification worker/client, Resend webhook | `internal/providers/worker_http.go:235-272`; `live_backends.go:322-345`; `api.go:559-601` | Local notification test; signature/dedupe tests; source review | **PARTIAL** local Redis? (Resend) fixed path; **FAIL** worker template enforcement P2-03/P2-06; live `BLOCKED` |
| Inference worker is model-only, strict schema/bounds, untrusted output | Inference server/client/live adapter; draft prompt | `internal/providers/worker_http.go:275-313`; `live_backends.go:369-410`; `api.go:378-447` | Local golden/draft; source review | **FAIL/PARTIAL** P2-04; live `BLOCKED` |
| UI shows exact recipient/subject/body, short digest, six blocked reasons, real events; XSS-safe | Embedded UI | `internal/host/ui/index.html:54-197`; `internal/host/ui_test.go` | Static HTML assertions; source review; no browser/DOM tests | **PASS** for `textContent`/state strings/warning; **FAIL test proof** for actual JS/CSRF/unknown outcome; see P1-08/P3-03/P3-05 |
| RLS tenant isolation across tenant-owned tables | Migration RLS policies; tenant transactions | `internal/store/migrations/...:257-294`; `store` tx helpers | `TestTenantRLSIsolation` only invoices/custom role; golden uses owner/superuser | **PARTIAL** basic invoice RLS **PASS**; full-table/live role **NOT VERIFIED**; P2-08 |
| Corpus: 12–18 delivered Gmail messages across 4–6 threads, real IDs/timestamps, four adversarial cases | Demo fixtures; seed; corpus verify | `internal/evidence/corpus.go`; `internal/host/seed.go`; `Taskfile.yml:53-61`; `docs/demo-corpus.md` | `go run ./cmd/chase-core -verify-corpus`; docs/source inspection | **FAIL/NOT VERIFIED** P1-07: 4 synthetic docs/6 synthetic messages/3 threads; no live delivery |
| Secrets/token custody; no provider credentials in browser/agent; worker credential separation | Gmail vault, service tokens, agent, UI | `internal/security/gmail_vault.go`; `service_token.go`; `cmd/chase-agent/main.go`; `ui/index.html` | Vault tests; token tests; source review | **PASS** vault AES-GCM local; **FAIL** shared token secret P0-02; live credential proof `BLOCKED` |
| Miniapp Studio v0.2.12 integrity/unmodified; F1 untouched | Module versions/replacements; worktree status | `go.mod` (v0.2.12 modules); Miniapp Studio worktree `b7908b1` | `go mod verify`; git status worktree; filesystem scan of `miniapp-studio-main` | **PASS** for reviewed worktree clean/no CHASE files/F1 untouched; `miniapp-studio-main` not a git repo so ignored/untracked proof **NOT VERIFIED** |
| Taskfile/operational safety; disposable PG18; no live destructive defaults | Taskfile, test-db.sh, live-preflight | `Taskfile.yml`; `scripts/test-db.sh`; `scripts/live-preflight.sh` | Static review; `./scripts/test-db.sh` runs; no live tasks executed | **PASS** local disposable PG18 and no secret values printed; `core:seed` local-only hides live seed need; no deploy/provision task; live `BLOCKED` |

---

# F. Demo readiness gaps

## Code changes required before January 1

1. **Fix authentication and membership binding (P0-01):** Restrict login to the provisioned Owner/member email; add membership lookup, nonce/PKCE, browser-bound state cookie, and token validation; test unknown Google account rejection. Also fix Gmail mailbox identity binding (P1-02).
2. **Separate service credentials (P0-02):** Replace shared `CHASE_SERVICE_TOKEN_SECRET`; give Core/workers/agent independent token keys/scopes, remove agent secret access, add audience/operation/tenant binding and negative tests.
3. **Resolve Gmail credential path (P1-01):** Owner decision between Option A temporary bounded Core-owned transport or Option B reduced no-send demo is due December 28 EOD Asia/Manila; do not choose silently. If Option A, wire credential binding and auth-header tests; if Option B, remove live-send claims and gate UI.
4. **Fix evidence verification (P1-03/P1-04):** Verify passage/page/section against exact Box source and content hash; enforce Box tenant root/descendants; preserve Pinecone page/section/chunk metadata; enforce namespace/filter/error handling; add adversarial tests.
5. **Fix Flow recovery (P1-05):** Wire `execb.NewSweepWorker`, `SweepPeriodicJob`, unfenced ops client, and `host.EnqueueResumeFor`; test expiry/stuck/restart.
6. **Fix direct endpoint authorization (P1-06):** Put dashboard/Gmail sync/Stripe behind API v3 commands/queries with explicit owner/role checks; register Stripe operation; do not expose direct service calls.
7. **Persist/surface Gmail UNKNOWN (P1-08):** Map held/unknown Effect outcome to `ActionUnknown`, audit/run event, and `gmail_outcome_unknown`; prevent automatic retry; test ambiguous provider failure.
8. **Add defensive Flow/audit fixes (P2-01/P2-02):** Use `ApplyApprovalForWriter`/`RecordGmailResult` semantics, check RowsAffected/errors, wire Gmail read/blocked-state behavior, and add crash/replay/unknown tests.
9. **Fix live supporting-worker contracts if in golden scope (P2-03/P2-04/P2-05):** Enforce notification template/recipient; strict inference schema/bounds/fail-closed; invoice/amount/payment-bound Stripe with webhook mapping. Do not expand beyond approved supporting demos.
10. **Add admission manifest/check if required (P2-07)** and test coverage/CSRF hardening (P3-03/P3-05).

## Owner actions required

- Choose Gmail Option A or B by the December 28, 2026 EOD Asia/Manila deadline and record the decision; the reviewer did not choose or implement an exception.
- Confirm the authorized Owner Google email and Gmail mailbox; confirm the tenant ID and Owner membership.
- Provide/authorize live credentials for Fly/Neon/OAuth/Gmail/Box/Pinecone/Stripe/Resend/model Connector through the owner-terminal process (names only; no secrets printed).
- Approve the controlled Gmail sender/receiver accounts and expected corpus; ensure expected-results manifests stay outside agent runtime context.
- Approve any deployment/provisioning procedure; no live provisioning/deploy/Gmail send was performed in this review.

## Credentials/configuration required

- `CHASE_DATABASE_URL` with correct `CHASE_DB_MODE=neon`, Neon roles/migrations, and app-role RLS privileges.
- `CHASE_SERVICE_TOKEN_SECRET` replacement plan/per-service keys; `CHASE_TENANT_ID`, `CHASE_OWNER_EMAIL`.
- Google OAuth client ID/secret, redirect URLs, tokeninfo/auth URLs; `CHASE_GMAIL_KEY` and key version; Gmail OAuth connection for the Owner mailbox.
- Box credentials/root/folder IDs for the four approved documents; Pinecone API key/index host with established namespace/index schema/dimension.
- Stripe test-mode secret/price/URL/webhook secret; Resend API key/from/webhook secret; inference base URL/API key/model.
- Confirm worker deployment separation: Personal Agent always-on with no provider/DB credentials; Provider Worker Box/Pinecone/Stripe only; Notification Worker Resend only; Inference Worker model only; Core owns Gmail token custody.

## Live tests required

- Fly networking and process separation for Core, agent, provider worker, notification worker, inference worker; health/readiness and restart behavior.
- Neon migrations, app DB role privileges, RLS on all tenant tables, and cross-tenant probe with the real deployed role.
- Google OIDC login with authorized Owner and rejection of an uninvited Google email; Gmail OAuth connect/sync with mailbox identity check.
- Real Box retrieval/verification of the four documents; real Pinecone upsert/query with stable page/section/chunk metadata and tenant filtering; hash/page verification.
- Real Gmail send through the approved Flow with credential header proof; duplicate/conflicting approval, payload mutation, expiry sweep, restart/crash recovery, and ambiguous/unknown provider outcome.
- Stripe test-mode checkout and webhook signature/dedupe/invoice mapping; Resend approval-needed notification and webhook; model Connector structured output validation.
- Four mandatory adversarial cases: payment claim never marks paid; missing/unverifiable governing evidence fails closed; approved draft mutation invalidates approval; cross-tenant access leaks nothing.

## Corpus and rehearsal requirements

- Deliver approximately 12–18 realistically delivered Gmail messages across 4–6 threads, including unrelated/distracting messages, from controlled sender accounts; record real Gmail message IDs/thread IDs/timestamps/headers/content.
- Register one governing SOW plus supporting rate card, invoice, and delivery-acceptance documents in Box with stable file/version/hash relationships; seed/index deterministic chunks in Pinecone without overwriting originals.
- Keep expected results outside the agent runtime context; rehearse the complete Owner/browser → agent → evidence → approval → send/blocked flow end to end and capture evidence with truthful `LOCAL PASS`/`LIVE PASS`/`BLOCKED`/`NOT RUN` labels.

---

# G. Minimal remediation order

1. **Contain identity before any live deployment:** Fix P0-01 (membership/owner-bound OIDC login, state/nonce/PKCE, token validation) and P0-02 (per-service credentials, operation/audience/tenant scopes, remove agent shared secret, revoke old secret). Add negative tests.
2. **Resolve Gmail credential and mailbox identity:** Owner decision A/B by December 28; implement P1-01 and P1-02 (credential binding per decision, mailbox identity/membership verification, single tenant connection, no unauthenticated send).
3. **Make evidence and live provider contracts fail closed:** Fix P1-03 and P1-04 (Box root/ownership + content/page/passage/hash verification; Pinecone page/section/namespace/filter/strict decoding; SOW hash check). Add adversarial tests before trusting any demo evidence.
4. **Close the browser/API authorization boundary:** Fix P1-06 (route dashboard/Gmail sync/Stripe through governed API v3 operations or explicit owner/membership checks; register Stripe operation with server-side invoice binding; add negative auth tests).
5. **Restore durable recovery:** Fix P1-05 (framework sweep worker/periodic job/ops client and `EnqueueResumeFor`); add expiry/stuck/restart tests.
6. **Correct Gmail outcome/UI safety:** Fix P1-08 and P2-01 (persist unknown/failed action, audit/receipt, context/row checks, use checked helper logic) and add ambiguous-effect/crash tests.
7. **Build the approved live corpus and deployment procedure:** Fix P1-07 (guarded live seed/delivery, 12–18 messages/4–6 threads, real Box/Pinecone setup, no fabricated rows, explicit provision/deploy targets) and complete owner-terminal live proofs.
8. **Address remaining demo-blocking P2s only:** P2-03/P2-04/P2-05/P2-06 as needed for the approved supporting demos; P2-07 admission if required; then P2-02/P2-08 and P3 coverage/CSRF hardening. Do not undertake unrelated refactors or expand scope beyond the approved golden path.

---

# H. Review limitations

- **No live infrastructure was available or authorized.** Fly networking, deployment, process separation, Neon provisioning/migrations/role privileges, Google OAuth/OIDC login, Gmail read/send/connect, Box, Pinecone, Stripe test mode/webhooks, Resend, and model Connector behavior are `BLOCKED`/`NOT VERIFIED`. No live credentials were supplied to this review, no live tasks were run, and no real emails or external business actions were sent.
- **No OAuth/browser proof.** The review could not exercise Google login, Gmail OAuth callback, real browser JavaScript/DOM, CSRF behavior, or responsive UI behavior. UI validation was static source/HTML inspection plus `TestEmbeddedUIHasFourStatesAndSixBlockedReasons`; that test only checks strings and forbidden provider URLs.
- **Local golden path is a local simulation.** `TestGoldenPathRole2AAgentApprovalGmailSend` uses local `httptest` provider/notification/inference/Gmail doubles, local Box/Pinecone fixtures, and synthetic seed data. Its Gmail double does not require an `Authorization` header, and the provider/notification/inference doubles are local implementations. Passing it does not establish live provider integration.
- **Database test coverage is partial.** `./scripts/test-db.sh -v` passed 31 top-level tests (0 FAIL, 0 SKIP); `-race` also passed. The custom `chase_app_test` role test verifies invoice RLS only; host/golden tests use the owner/superuser test pool and reset schemas on the supplied disposable local DB. No real Neon role/privilege or full-table RLS proof exists.
- **F1 and Miniapp Studio integrity limits.** The Miniapp Studio worktree `/home/chaschel/Documents/go/worktrees/miniapp-studio-v0.2.11` was clean at `b7908b1142733347ea29c09eb0617a000a412ba3`; F1 was untouched. `/home/chaschel/Documents/go/miniapp-studio-main` is not a git repository, so untracked/ignored cleanliness there cannot be established via git; filesystem/content checks found no CHASE-specific files. Published module versions are v0.2.12; `go mod verify` passed and no local replace directive was observed in `go.mod`.
- **No secrets exposed.** Only environment variable names and source locations are reported; no key/token/password values are included.
- **Implementation-report claims challenged:** (1) Studio untouched — worktree clean, but second directory untrackable via git; (2) “36 integration tests” — actual 31 top-level PASS; (3) “golden path end to end” — local HTTP doubles only; (4) “Gmail Effect succeeds” — local unauthenticated double only; live send lacks credential binding; (5) “RLS isolation passes” — partial custom-role invoice test only; (6) “provider/worker contracts authenticated” — same symmetric secret with no operation scopes; (7) “corpus ready” — synthetic 4 docs/6 messages/3 threads, no live delivery; (8) “feature-complete” — no live deployment/corpus/credentials and multiple source defects; (9) “Flow replay issue fixed” — framework revalidation helps, but CHASE handler robustness/unknown outcome gaps remain; (10) “no commit because CHASE is not a Git repository” — false; CHASE is `main` at `b2ccdcd6da03974c2534337436ea83e2b397192b`, with only the two untracked plan files.
