# CHASE demo corpus and evidence notes

## Synthetic disclosure

The January 1 CHASE scenario is **synthetic demonstration data** (Acme Studio, Invoice INV-001, synthetic correspondence and documents). This disclosure belongs in demo/user-facing material only. It is intentionally **not** injected into the Personal Agent's system/developer instructions, tool responses, or runtime context; the agent must derive its conclusions from the artifacts and verified references.

## Required January 1 corpus

Per the final critical-path amendment in `plans/prompt3_min2_review.md`:

1. **One provider-backed golden scenario**
   - One controlled Gmail demo mailbox with roughly 12–18 realistically delivered messages across 4–6 threads, including a few unrelated/distracting messages.
   - Real Gmail message IDs, thread IDs, timestamps, sender/recipient headers, and content; never fabricate Gmail rows directly in Neon or the app.
   - One registered governing SOW plus supporting rate card, invoice, and delivery-acceptance documents in Box.
   - Real Gmail retrieval, real Box retrieval/verification, real Pinecone semantic retrieval, and real PostgreSQL 18 business state.
2. **Four mandatory adversarial cases**
   - Client claims payment was made, with no authoritative payment verification → invoice stays unpaid.
   - Governing evidence is missing or unverifiable → escalate/fail closed; never invent contractual basis.
   - Approved draft is changed after approval → previous approval no longer authorizes sending.
   - Cross-tenant access is attempted → no correspondence, evidence, proposal, or business record leaks.
3. **Blind evaluation corpus is post-January 1** and is not required for the January 1 demo.

## Local deterministic corpus

Canonical source: `benchmarks/scenarios/acme-invoice-dispute/` (see `benchmarks/README.md`). Its four documents define the text-native synthetic PDFs used by the January 1 golden scenario:

- `doc-sow` — governing SOW (payment terms and $150/hour senior design rate)
- `doc-rate` — supporting rate card
- `doc-invoice` — invoice INV-001
- `doc-delivery` — delivery acceptance

`internal/evidence.DemoDocuments()` derives DemoDocument fixtures from the scenario documents (identical text, identical content hashes). The canonical 14-message/5-thread correspondence is loaded from the same scenario by `internal/benchmark` for local fixtures and by the live sender automation for Gmail delivery; Core retrieves real Gmail IDs/threads/timestamps through its authorized read path and never writes fake Gmail rows into the business database on the live path.

`internal/evidence/pdf.go` builds and extracts text-native PDFs with page boundaries; OCR is deliberately out of scope. `internal/evidence.DemoChunks` keeps document ID, Box file/version, content hash, chunk ID, page, and section with every chunk.

The complete Owner-browser corpus packet is `docs/demo-corpus-delivery.md` (14 messages across 5 threads, delegating exact content to the canonical scenario files). Ground truth (expected behavior, relevance, adversarial cases) lives in `benchmarks-eval/scenarios/acme-invoice-dispute/evaluation/`, outside the agent runtime context and outside every shipped binary; the deterministic runner is `task benchmark:verify` (`BENCHMARK PASS`).
