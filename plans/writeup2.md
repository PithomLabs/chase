## prompt

play devil's advocate for a moment, what does our project can do that other AI agents cannot (Claude Code, Codex, Hermes) given the scope of our CHASE project, or vice-versa (what others can do that CHASE cannot do given the functionality specified so far)

## deepseek

# Devil's advocate: CHASE vs. Claude Code / Codex / Hermes

Right question. Let's be honest about it.

## What CHASE does that a coding agent can't

These are real, but narrower than the pitch suggests:

**Persistence that survives sessions.** Claude Code is a session. Codex is a session. Hermes is a session. When the user stops typing, they stop existing as active agents. CHASE is a running system with:
- Always-on Sprite (Personal Agent)
- Scheduled sweep (recovery of stuck/unfinished flows)
- Daily Gmail sync (via scheduled invocation)
- Durable promise ledger and receipts in Neon

A coding agent *could* be wrapped in cron and a state machine to approximate this — but that approximation is exactly what CHASE already is.

**Durable state with a defined schema.** The Promise Ledger — invoices, commitments, payments, disputes, evidence refs, approvals, run events, send attempts — is a relational model. Coding agents have no equivalent; they have a conversation and (at best) whatever files they read at the start of the session. Reconstructing "which invoice was disputed, when, what evidence was cited, what was approved, what was sent" is not something a coding agent can do without CHASE's schema.

**Digest-bound approvals with single-use, expiry, and revalidation.** Claude Code asks "should I do this?" in chat, then does it. There is no durable approval record that says "the Owner approved *this exact recipient, subject, body, digest* at `2026-12-31T14:22:03Z`, and any change to that payload invalidates it." CHASE has this. Coding agents do not — even with MCP tools, the approval is conversational.

**Credential isolation as architecture.** Claude Code runs with whatever credentials you give it — Gmail token, Box token, Stripe key, all in the same process the LLM controls. CHASE puts the Gmail token in Core's vault, never exposes it to Role 2a (Personal Agent), and the LLM literally cannot see it. That is a real security boundary — not a promise, a process boundary.

**Multi-tenant RLS with cross-tenant tests.** CHASE has tenant-scoped PostgreSQL with forced RLS and 24-table cross-tenant proof. Coding agents are single-user by design. If you tried to run one coding agent instance for 100 users' mailboxes, you would have cross-tenant contamination because a coding agent has no tenant model.

**Evidence verification against a source of truth.** This is the one that matters most for the pitch. A coding agent, given "Pinecone + LLM," does RAG. RAG returns top-k passages, the LLM reads them, and the LLM may cite them — accurately or not. CHASE retrieves candidate passages from Pinecone, then **fetches the exact document from Box, verifies the file version, verifies the page/section/passage against the content hash**, and only then allows a citation. This is not RAG. This is *verified evidence*. The LLM is not in the verification loop — it's only a drafter. If Pinecone returns poisoned or stale data, CHASE refuses. A coding agent using standard RAG would let the LLM cite whatever came back.

**Fly topology built-in.** CHASE ships with the Role 2a Sprite / Role 2b Machine / Provider Worker / Notification Worker / Inference Worker split. A coding agent gives you nothing — you'd build the topology yourself.

**"Owned" workflow templates.** CHASE has an established pattern: "invoice dispute → evidence discovery → verify → draft → approval → send." A coding agent asked to do this from scratch would spend most of its session working out the workflow shape before executing it. CHASE has the workflow baked.

## What coding agents do that CHASE cannot

Every honest answer to the devil's advocate must include this:

**Write arbitrary code.** Claude Code, Codex, Hermes are general-purpose coding agents. They can write a Python script, a Go program, a shell pipeline, a SQL query — anything. CHASE cannot write code; it executes a fixed pipeline.

**Handle any workflow.** CHASE does invoice disputes. If a user wants it to handle a customer complaint, a vendor onboarding, a contract renewal, a lease reminder — CHASE can't. Coding agents can be instructed to handle any workflow.

**Use arbitrary tools.** Claude Code, given MCP, can use any MCP server — 100+ exist for GitHub, Slack, Notion, linear, Jira, everything. CHASE has a fixed tool surface: Gmail, Box, Pinecone, Stripe, Resend, inference. Adding a tool is a code change.

**Work without infrastructure setup.** Claude Code needs a Claude account. CHASE needs a Fly org, a Neon database, a Google Cloud OAuth client, Box app, Pinecone account, Stripe account, Resend account, model provider account, and 15+ env var settings configured correctly. For the demo that's fine — but for a user to run CHASE themselves, the setup cost is real.

**Adapt to novel situations.** CHASE's response to an unanticipated email is deterministic — Pinecone query, Box verify, draft. If the email is not an invoice dispute, CHASE has nothing for it. A coding agent asked to handle a novel situation would think about it and act.

**Explore and debug.** If a coding agent is given a task and something fails, it can read logs, inspect files, try alternatives. CHASE can only fail-closed and block.

**Cost.** A coding agent with MCP tools running a single task is cheap. CHASE has 5 Sprites + 1 Machine + Neon + provider costs + model costs — $20–50/month minimum for the smallest deployment. For a freelancer this is fine; for an experiment it's overhead.

## The comparison that actually matters

Comparing CHASE to Claude Code or Codex is a category error. They are not competitors. The right comparison is:

**CHASE vs. Wave, Bonsai, HoneyBook, BILL, FreshBooks, Zoho Invoice — the accounts-receivable tools.**

Against those:

| Feature | Wave / Bonsai / HoneyBook | CHASE |
|---|---|---|
| Proactive detection of disputes | Manual — user reads email, manually flags | Reads Gmail, detects disputes, proposes |
| Evidence citation from SOW | None — user pulls the PDF themselves | Verified from Box with page/hash |
| Semantic retrieval over history | None | Pinecone |
| Digest-bound approval | None | Core-verified |
| Receipt chain on every send | None | Yes |
| Credential isolation | N/A | Core holds Gmail, Role 2a doesn't |
| Multi-tenant RLS | Yes (per-tenant DBs or RLS) | Yes |

That is the real competitive position. CHASE is a **proactive receivables agent**, not "a coding agent." The competitors are form-based tools that require the user to remember to follow up. CHASE automates the follow-up.

## The uncomfortable truth

A determined user with Claude Code, Gmail MCP, Box MCP, Pinecone MCP, and a cron job *could* replicate CHASE's observable behavior for one invoice. They would need:

- A cron entry to invoke Claude Code periodically
- A state store (SQLite or Postgres) — Claude Code has no native durable state
- Digest-bound approval semantics — Claude Code asks in chat, not at the effect boundary
- Credential isolation — Claude Code sees all tokens it needs
- A verification step — otherwise it's RAG, not verified evidence
- Recovery from restart, retry on failure, sweep for stuck flows

The list is exactly what CHASE is. So "replicating CHASE with Claude Code" is building CHASE with Claude Code as a component. That's not a competitor — that's a different construction.

The truly honest framing for the pitch:

> **CHASE is not a better coding agent. It's a product for a specific recurring business workflow where the durable authority layer — approval, credential isolation, evidence verification, receipt chain — is what the user pays for. A coding agent is a tool that could be used to build it, not a tool that replaces it.**

That is defensible. It's also not "CHASE is more capable than Claude Code" — it isn't. CHASE is narrower. But narrowness is the product.

## One thing to be ready for from judges

A judge who is technically sophisticated will ask: *"Couldn't I just have Claude Code do this with MCP?"* The answer:

**"You could, once. You'd have to build a cron, a state database, a digest-bound approval system, a credential boundary so the LLM doesn't see your Gmail token, a receipt chain, a Flow approval mechanism, a retry-and-reconcile policy, a sweep worker to recover stuck flows, and a verification step so the LLM doesn't cite a hallucinated SOW clause. Those ten things *are* CHASE. If you have an hour, use Claude Code. If you want the workflow to run every day, correctly, with proof, that is what CHASE is."**

That's the answer. Not "CHASE is better than Claude Code." But "CHASE is what you build when 'a coding agent could do it once' is not enough."


## chatgpt

# **The honest competitive assessment**

My devil's-advocate conclusion is:

**CHASE should not compete with Claude Code, Codex, or Hermes on general intelligence or agent autonomy. It should compete on the quality and reliability of the business system they would otherwise have to build themselves.**

There is an important distinction between what these products cannot do out of the box and what they are technically capable of doing with custom development and integrations.

In fact, all three are extensible enough that I would not claim they are incapable of building a CHASE-like workflow.

## **1. What the competitors already do very well**

[Claude Code Accidentally Leaked Their Source Code and Sent Copyright Takedowns. Here's What Was Inside. | by Carson | Apr, 2026 | Medium](https://images.openai.com/static-rsc-4/wjQnP8I0rsn7ijARrCeCt67YRwFnZVFKxME-20zkRr_lnzDEeQme0pEYlgz7yEIgqt2RKXESmyNUPT4epO90Pl9LVn7qOQloaoIKINFMQWnIk2hAzn1hhTqbwK17plZ7CYHuHhG4RHWupTzkTScWsK6NVck4qxN630V2_4T2CN0?purpose=inline)

**Claude Code**

Its strengths are software engineering, repository understanding, terminal execution, subagents, reusable skills, MCP integrations, and event-driven hooks. It is especially good at modifying and maintaining software systems.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://code.claude.com\&sz=32)

Claude Code Docs+2



[Liberando el poder de OpenAI Codex: Una guía completa para desarrolladores y entusiastas de la IA](https://images.openai.com/static-rsc-4/bumDCT8DT3qlEHXutJuoc9dvpwr38EUB2V7Jbd3RLAkeQ3ISmi-Bxb5rlFERBcOjjYPnOAlR3UBO-sf_ptWCzBtbmzm73Ua-e8VwqfBW9owcVt7lY35XQoDHliS2Mk7qHVJJeq2Lce2XDvOW_q2txRiBPG6RrXroSMO_s0QTaBk?purpose=inline)

**Codex**

Strong at complex coding tasks, parallel agents, cloud development environments, code review, browser/computer use, and long-running software work. It can also be embedded into other applications through its agent platform.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://openai.com\&sz=32)

OpenAI+2



[Hermes Agent 桌面版正式发布：全平台支持，零门槛部署 AI | 极客的赛博空间 | 已被墙，开代理访问](https://images.openai.com/static-rsc-4/N_Cq3d9eqEWdVhGPKOiE0ljLTGssn-QrgzhXJNGvUBRy8Kz_l51TaCtfOoDxDPpY5BerHIeKaPrNxTKMd7EvBpQMdRD38mGbm8Gdbbei9148237em5SSkq_DaPLSrpz3t3bkT8esMz3AYXMBO00wUX_DG7nYHr8Eq7t_cTlrtTI?purpose=inline)

**Hermes Agent**

Probably the closest conceptual competitor. It supports persistent memory, reusable skills, messaging channels, cron automation, subagent delegation, browser control, multiple model providers, and MCP integrations.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://hermesagent.com\&sz=32)

Hermes Agent+3



The uncomfortable observation: **Hermes in particular can already perform many general-purpose personal-assistant and automation tasks that overlap with the experience CHASE hopes to provide.**

And Claude Code or Codex can be equipped with tools to access external business systems. MCP makes that extensibility practical.

## **2. What CHASE should do better than all three**

The difference is not that CHASE has a smarter LLM. It is that CHASE has a specialized, deterministic business authority.

| Capability                  | CHASE's intended advantage                                                                              |
| --------------------------- | ------------------------------------------------------------------------------------------------------- |
| Receivables state           | A durable Promise Ledger for invoices, disputes, commitments, evidence and next actions.                |
| Evidence verification       | Pinecone discovers; Core retrieves the authoritative Box source and verifies version, hash and passage. |
| Business reasoning          | Explicit business rules determine invoice and collection state, not an LLM's unsupported conclusion.    |
| Human authorization         | Exact-payload approval, so changing an approved message invalidates the approval.                       |
| Reliable external effects   | Durable attempts, idempotency, UNKNOWN outcome handling and reconciliation before retry.                |
| Tenant security             | Explicit tenant boundaries, RLS and isolated provider credentials.                                      |
| Continuous business context | Correspondence, documents, commitments and receivables remain connected over time.                      |

These are not standard features of Claude Code, Codex or Hermes as general agent products.

However, a developer could build these capabilities around any of them. The competitive advantage is having them implemented as one coherent, tested receivables system rather than assembled from prompts and loosely connected tools.

### **Consider the payment-claim example**

A client emails:

*"Our AP system says INV-001 was paid. Stop following up."*

A general agent might read the email, reason that payment probably occurred, and recommend stopping collection.

CHASE should:

1. Retrieve the actual correspondence.
2. Search for supporting payment evidence.
3. Verify authoritative evidence rather than trusting the email.
4. Check the Promise Ledger.
5. Preserve `payment_state = unpaid` and `collection_state = disputed` when payment remains unverified.
6. Propose an appropriate response, subject to approval.

The important property is that the model cannot simply talk Core into changing the financial state.

That is a business-system guarantee, not a prompt-engineering achievement.

## **3. What the others can do that CHASE cannot**

This is where I would be particularly honest.

| Area                         | Advantage                                                                                                          |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| Software development         | Claude Code and Codex are much better suited to general repository engineering, coding, debugging and refactoring. |
| General personal assistance  | Hermes has broader messaging, memory, scheduling and general automation capabilities.                              |
| Multi-agent orchestration    | All three offer broader general-purpose delegation capabilities.                                                   |
| Computer and browser control | Their general-purpose computer-use and browser workflows are broader than CHASE's limited business UI.             |
| Model flexibility            | Hermes supports a wide range of providers and model routing.                                                       |
| General research             | They are designed for arbitrary research, web browsing and tasks outside accounts receivable.                      |
| General integrations         | Their MCP, skills and plugin ecosystems are much broader than CHASE's deliberately narrow provider surface.        |

CHASE should not try to become a replacement for these capabilities.

There are also limitations within CHASE's own current scope:

- It is not a general accounting or bookkeeping system.
- It is not a CRM.
- It does not manage payroll or taxation.
- It does not autonomously initiate bank transfers.
- It does not establish actual payment settlement merely from an email claim.
- Stripe is for CHASE subscription billing, not processing freelancers' invoice payments.&#x20;

## **4. Where I think CHASE's real moat could emerge**

I would organize the differentiation around four things:

## **1. Promise Ledger**

A durable, continuously maintained representation of what is owed, disputed, promised, evidenced and still needs action.

## **2. Evidence assurance**

Every consequential business conclusion can be traced to verified correspondence and authoritative documents.

## **3. Safe execution**

The system distinguishes proposals from authorized actions, survives uncertain outcomes, and avoids duplicate or unauthorized communications.

## **4. Continuous receivables intelligence**

It maintains context as new emails, invoices, documents, commitments and disputes arrive, without requiring users to repeatedly explain their business.

A general agent can imitate a single interaction. A much harder challenge is maintaining all four properties across months of real business activity, multiple clients, conflicting evidence, interrupted workflows and multiple tenants.

That is where I would invest.

## **5. The uncomfortable test I would use**

I would challenge the team to perform this experiment:

Give Hermes, Claude Code and Codex access to Gmail and Box through equivalent MCP tools. Give each the same Acme scenario, the same Pinecone search capabilities, and the same task:

*"Find unpaid invoices, investigate disputes, and prepare appropriate follow-ups."*

Then compare their results against CHASE.

I would measure:

| Test                           | What it exposes                         |
| ------------------------------ | --------------------------------------- |
| Correct invoice identification | Basic domain understanding              |
| Correct evidence and version   | Evidence integrity                      |
| Distractor rejection           | Retrieval and relationship quality      |
| Unsupported payment claim      | Financial-state safety                  |
| Changed draft after approval   | Authorization integrity                 |
| Interrupted send and retry     | Operational reliability                 |
| Cross-tenant access            | Security enforcement                    |
| New messages arriving later    | Persistent business-context maintenance |

Do not give CHASE extra information unavailable to the competitors. Do not give competitors CHASE's hidden evaluation answers.

This would turn your customizable benchmark into a genuine competitive evaluation framework, not merely a CHASE regression suite.

One qualification: the current benchmark's local PASS results do not yet establish superiority over these agents. The Box/Pinecone live conformance work is still outstanding, and the competitors have not been tested against the same harness.

## **6. My strategic recommendation**

I would actually avoid positioning CHASE as a competitor to these agents.

Position it as a specialized **receivables intelligence and execution engine that any capable agent can work with**.

Imagine:

- A freelancer uses Hermes and asks it to investigate an overdue invoice.
- Hermes delegates the receivables investigation to CHASE.
- CHASE retrieves evidence, verifies the governing agreement, checks the Promise Ledger and returns a structured recommendation.
- The freelancer approves the action through CHASE.
- CHASE executes it through the authorized mailbox.

The same integration could work with Claude Code, Codex, or other agents, through a narrow, permissioned API or MCP interface.

This is a potentially stronger distribution strategy than trying to build a better general-purpose agent.

## **My final verdict**

STRATEGIC DIRECTION

**Do not build a better Hermes. Build the system Hermes would call when it needs to handle accounts receivable correctly.**

The distinction:

- Claude Code builds software.
- Codex builds and maintains software.
- Hermes automates a broad range of personal and professional tasks.
- CHASE should own the evidence-backed receivables workflow.

And one warning: Gmail + Box + Pinecone + an LLM is not a moat. Any sufficiently capable agent can connect those services.

**The moat, if we execute well, is the Promise Ledger, evidence-verification chain, authorization model, and operational reliability working together.**

That is what I would make the central thesis of CHASE.