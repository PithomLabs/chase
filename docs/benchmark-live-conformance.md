# Benchmark live provider conformance checklist

Status: **NOT RUN** — no live Box, Pinecone, or Gmail execution is
authorized or claimed by the local benchmark increment. Local
deterministic tests prove application-level contract behavior only
(`LOCAL CONTRACT PASS` / `PRODUCTION ADAPTER TEST PASS`); they do not
prove live provider behavior.

Run only after separate Owner authorization, in this order:

## Box (authoritative source verification)

- [ ] Upload/confirm the scenario documents in the tenant Box root;
      record live file IDs and version IDs.
- [ ] `Verify` each document: file exists, version matches, SHA-256
      matches the scenario content hash, page texts extract exactly.
- [ ] Negative probes: stale version rejected, changed content under
      an old hash rejected, file outside tenant root rejected,
      missing file rejected.
- [ ] Record live evidence (file/version/hash triples) in
      `plans/evidence/` without credentials.

## Pinecone (discovery only)

- [ ] Upsert scenario chunks into the tenant namespace with full
      provenance metadata (document, Box file/version, content hash,
      chunk, page, section).
- [ ] Paraphrased queries return the relevant chunks; metadata is
      preserved end-to-end to Core.
- [ ] Negative probes: wrong tenant/namespace returns nothing,
      stale-version metadata is detectable, duplicate chunk IDs are
      visible, empty result is clean.
- [ ] Confirm Core independently verifies every relied-upon passage
      against Box before use (Pinecone text alone never becomes
      evidence).

## Gmail (live corpus)

- [ ] Owner connects the three controlled sender accounts in the
      dashboard (browser consent per account).
- [ ] Owner presses the single corpus send action; delivery rows
      reach `applied` for all 14 messages with real Gmail IDs.
- [ ] Sync Gmail through Core; verify 14 messages / 5 threads,
      sender identities, and binding outcomes (threads 1, 4, 5 bound;
      2, 3 excluded) against the scenario manifest.
- [ ] Only then may results be labeled `GMAIL LIVE PASS` /
      `END-TO-END LIVE PASS`.

## Labels

| Label | Meaning |
|---|---|
| `BENCHMARK PASS` | Deterministic local execution + assertions pass |
| `LOCAL CONTRACT PASS` | Local adapter contract tests pass |
| `PRODUCTION ADAPTER TEST PASS` | Production adapters pass tests behind fake transports |
| `GMAIL LIVE PASS` | Real Gmail corpus retrieved and verified |
| `END-TO-END LIVE PASS` | Live Gmail + Box + Pinecone + Core independently verified |
