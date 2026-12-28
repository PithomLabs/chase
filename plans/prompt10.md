Agreed. **The priority now is to get CHASE deployed and accessible through Fly, not spend more time expanding the benchmark.** With the January 1, 2027 demo deadline, I would move to live deployment readiness immediately.

There is one important safeguard: **do not blindly approve digest&#x20;**`b91c09db…`**&#x20;yet.**

Since commits `597a9bb`, `ea2773e`, `af97ce2`, and `2913f32` were created after the deployment plan was prepared, we must verify that the pending approval actually covers the current source and migrations, particularly migration `000007`.

### **Next instruction to the coding agent**

```plaintext
Proceed toward live CHASE deployment on Fly.io.

First perform a read-only live deployment preflight.

1. Verify HEAD is 2913f32 and the complete commit chain is intact.
2. Verify the working tree and exact deployable source snapshot.
3. Verify that the pending approval digest b91c09db... binds the
   actual current deployment plan, source revision, migrations,
   targets, and permitted operations.
4. Explicitly verify that migrations 000001 through 000007 are
   accounted for, including migration 000007's scenario registry.
5. Verify Fly organization, app, Machine/Sprite targets, Neon
   PostgreSQL 18 connectivity, and required configuration.
6. Verify secret availability by names/status only. Never expose
   secret values or ask the Owner to copy credentials.
7. Confirm the intended topology: one Core Machine and four
   separate Sprites, preserving all credential boundaries.
8. Verify the existing Box, Pinecone, Stripe, Resend and model
   integration configuration without performing provider mutations.

If the old approval digest does not bind the current deployment
snapshot, regenerate the plan and require a fresh Owner approval.
Never reuse stale authorization.

After completing preflight, present:
- Actual deployment plan digest.
- Exact source commit.
- Migration list.
- Fly resources to be created or changed.
- Neon resources affected.
- Rollback strategy.
- Any remaining blockers.

STOP before live mutations and wait for Owner browser approval.

After approval, independently execute and verify:
- Neon migration.
- Core Fly Machine deployment.
- Four Sprite deployments.
- Provider connectivity and health checks.
- Browser-accessible CHASE dashboard.
- Gmail receiver and three sender OAuth connections.
- Controlled 14-message corpus delivery.
- Gmail synchronization and case verification.

Do not send real customer-facing collection messages.
Preserve all existing security and approval requirements.

Zero Owner CLI. No manual .env editing or credential copying.
Do not modify Miniapp Studio or F1.
```

### **What I want to see at the end**

## **CHASE live deployment**

1. **Live URL** — dashboard opens in the browser.
2. **Core** — healthy Fly Machine connected to Neon PG18.
3. **Four Sprites** — Personal Agent, Provider Worker, Notification Worker, Inference Worker.
4. **Real integrations** — Gmail, Box and Pinecone verified through their actual providers.
5. **Golden scenario** — 14 real Gmail messages retrieved and correctly associated with Acme INV-001.
6. **End-to-end demo** — evidence-backed response reaches the Owner approval screen.

My priority is a working, browser-accessible CHASE with one complete, verifiable receivables scenario. Everything else is secondary until that works.