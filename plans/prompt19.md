## prompt

**Subject: Live evidence failures after round 9b — Box gateway 5xx investigation, stale Pinecone candidate interaction with prompt18, and a deploy-sequencing deadlock. Requesting rulings before any further live action.**

Context: prompt18 Phase 1+spike is implemented, gated, and pushed
(`76b8486`, `cb77313`, `5410bcf`, `91bdca2`) but NOT deployed.
Sequencing held it behind Meta Start review acceptance on round 9b.
That acceptance is now blocked by the failure below. No code was
changed during this investigation; evidence is from live DB reads,
sprite logs, and in-sprite probes (status codes/booleans only, no
credential values accessed or printed).

### Observed (live DB, chase_agent_runs/events)

Three consecutive Start review runs failed
`evidence_check_unavailable`:

- 00:53Z run: cycle 1 verified evidence **3/3** (pre-9b-restart
  worker process). Cycle 2 (reclaim after transient draft failure)
  died at `c0:pinecone_query/replay_unavailable`, terminal under
  round-9b code.
- 01:44Z run (after 01:24:51Z 9b provider-worker restart):
  `[c1:box_fetch/upstream_http_5xx, c2:box_fetch/upstream_http_5xx,
  c3:box_fetch/upstream_http_5xx, c4:box_validation/version_mismatch]`
- 02:21Z run: identical detail, byte for byte.

The identical c4 `version_mismatch` appears in every run. Live
`LiveBoxOps.Verify` echoes the *requested* version into its response,
so a post-fetch version mismatch cannot fire — c4 is a **pre-fetch**
rejection: the Pinecone candidate's `box_version_id` disagrees with
the registered document. The index carries at least one stale chunk
while c1–c3 verify whenever Box fetches succeed (as at 00:53Z).

### Exonerated by direct probe (02:24–02:31Z, provider sprite `chase-provider-worker`)

Worker runs gateway mode (no `BOX_ACCESS_TOKEN`/`PINECONE_API_KEY`
in env; `http://sprite.internal/v1/gateway/...` attaches credentials
platform-side). Process env == `service.env` byte-for-byte (verified
per-variable). Binary is go1.27.3, built at the 01:24Z 9b restart;
prompt16's provider diff is inference-only (deliberate client split
preserving Box timeouts), so no Box code regression in 9b.

From inside the sprite, shell processes (curl and Python
`http.client` with exact Go header shape incl. `Accept-Encoding:
gzip`) against the gateway, **cold** (explicit suspend, then first
probe 1s after VM resume) and warm:

- `GET /users/me` → 200 in ~0.14s, every round (8/8 cold rounds).
- Tenant root folder, SOW file metadata, SOW content → all 200.
- Full ancestry chain (file parent → root) → 200 each hop.
- Unauthenticated direct `api.box.com` → 401 in 0.1s (egress/DNS fine).
- Worker HTTP stack: `/healthz` 200 in <1ms; unauthenticated
  `/v1/box/verify` correctly 401 in <1ms. Process up 65 min, no
  restarts since 01:24:51Z.

Core logs contain nothing in the failure windows (deployed binary
logs no per-request/provider-attempt lines — prompt18 Commit 1's
attempt slog is undeployed). Sprite logs show only
hibernate/resume lifecycle; the worker logs nothing per request.

### Remaining hypotheses (ranked)

1. **Transient Box-connector outage window at the Fly gateway/Box
   side, roughly 01:44–02:22Z.** Fits everything: Pinecone (separate
   connector route) succeeded seconds before the Box failures in the
   same runs; shell probes are flawless by 02:24Z; no code/env/binary
   change explains a Box-only break. Cannot be verified
   retrospectively from here.
2. **Worker-process gateway-session state.** The worker process
   (started 01:24:51Z) is the one constant across both failures;
   every successful probe used fresh shell/Python processes with new
   gateway sessions. A restart-then-re-click discriminates this from
   (1) — but a success after restart is ambiguous if (1) also passed.
3. Core→worker Fly-proxy 502s during sprite resume. Weak: Pinecone
   succeeded first in both runs, so the worker was reachable.

Note the deployed envelope collapses gateway 5xx, worker
`internal_error` (e.g. malformed 200 bodies), and unauthenticated
worker 5xx into the single detail string `upstream_http_5xx` —
these hypotheses are indistinguishable in current telemetry.

### The deadlock and the stale-candidate trap

- Prompt18 deployment waits for Meta acceptance; Meta acceptance
  requires one successful Start review; Box flakiness of exactly the
  class prompt18 fixes (transient-only → recoverable cycles,
  Retry-After lease extension, attempt diagnostics) blocks it.
- Worse: with the index as-is, prompt18's strict mixed rule
  (your review clarification 3) means a future Box flake on c1–c3
  plus the permanent stale c4 blocks **immediately** — no recoverable
  cycles ever engage while that chunk is stale. The resilience goal
  is defeated by a discovery-layer artifact, since Pinecone is
  explicitly candidate-discovery-only, never evidence truth.

### Questions for your ruling

1. **Sequencing:** deploy prompt18 (or a diagnostics+recovery subset)
   before Meta acceptance, breaking the current order? Or hold the
   line and loop restart/re-click until Meta passes naturally?
2. **Immediate live action order:** restart the provider sprite
   (fresh process+gateway session) before the Owner's next Start
   review click, or click first as the cleaner experiment?
3. **Stale candidate:** re-index the stale chunk operationally
   (upsert with the registered version), or reclassify pre-fetch
   candidate-vs-registry mismatches (stale index entries) as dropped
   discoveries rather than permanent candidate failures — and if so,
   does the strict mixed rule survive for fetch-time permanent
   failures only?
4. **Observability:** should the worker log Box upstream
   operation/status (and gateway-vs-direct distinction) before
   envelope mapping, beyond prompt18's Core-side attempt slog?
5. **Deploy verification:** should the live verify step include a
   synthetic end-to-end BoxVerify through the worker (currently only
   health endpoints), so a gateway-connector outage is caught at
   deploy time instead of by the Owner's first Start review?

Immediate next step from the implementing agent, pending your
ruling: none taken. The provider sprite was suspended/exec-probed
only; the worker process is untouched.

## answer
