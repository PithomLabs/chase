I would adopt the benchmark proposal, with a few important corrections. **Keep the completed sender automation; make the versioned benchmark corpus the canonical source that drives it.** This combines the work already committed with a more credible, reproducible demonstration.

## **Consolidated plan: CHASE benchmark corpus**

### **1. Canonical repository structure**

```plaintext
demo-corpus/
├── README.md
├── case.yaml
├── manifest.yaml
├── corpus.lock
├── correspondence/
│   ├── 001-client-inquiry.md
│   ├── 002-rate-question.md
│   ├── 003-hours-dispute.md
│   └── ...
├── documents/
│   ├── sow.md
│   ├── rate-card.md
│   ├── invoice.md
│   └── delivery-acceptance.md
└── evaluation/
    ├── expected-behavior.yaml
    └── adversarial-cases.yaml
```

Every correspondence file has structured YAML front matter and a natural-language body. Use stable corpus message IDs and logical conversation groups, **not invented Gmail message or thread IDs**.

The manifest contains delivery metadata and relationships, not expected answers or relevance labels. Hash the canonical corpus deterministically using `corpus.lock`, avoiding a self-referential hash inside the manifest.

### **2. Make Box and Pinecone integral to the benchmark**

This is the most important part for Hackmas.

**Box — authoritative evidence repository**

Store the SOW, invoice, rate card, and delivery acceptance with identifiable file versions and content hashes.


**Pinecone — semantic discovery engine**

Index correspondence and document chunks, with metadata linking each result to its original source, case, tenant, and document version.

**CHASE Core — evidence verification and decisions**

Pinecone finds candidate evidence. Core retrieves the original from Box or the actual correspondence source, verifies its identity and content, and makes the receivables decision.

This demonstrates a meaningful relationship: Pinecone helps find the right evidence; Box allows CHASE to establish exactly what that evidence says and where it came from.

Pinecone is never treated as the authoritative document store.

### **3. Three distinct execution paths**

| Path                     | Input                                                  | Expected status        |
| ------------------------ | ------------------------------------------------------ | ---------------------- |
| Deterministic benchmark  | Versioned corpus through benchmark adapter             | `BENCHMARK PASS`       |
| Live Gmail               | Existing sender automation, actual Gmail retrieval     | `GMAIL LIVE PASS`      |
| Integrated demonstration | Gmail correspondence + live Box + live Pinecone + Core | `END-TO-END LIVE PASS` |

One important correction to the original proposal: **never load synthetic messages into&#x20;**`chase_gmail_messages`**&#x20;and pretend they came from Gmail.**

Use a distinct benchmark source adapter. It can feed the same domain-level correspondence interface without fabricating provider records.

The existing sender automation remains intact. It materializes the exact canonical correspondence into actual Gmail messages and preserves the real Gmail identifiers separately as delivery evidence.

### **4. Separate runtime from evaluation**

This is non-negotiable.

| Runtime can access | Evaluation only             |
| ------------------ | --------------------------- |
| Initial case facts | Expected findings           |
| Correspondence     | Relevant/distractor labels  |
| Source documents   | Expected evidence citations |
| Delivery manifest  | Expected business decisions |
| Source provenance  | Adversarial outcomes        |

The evaluation directory must never enter the Personal Agent's runtime context or be accessible through its tools.

### **5. Evaluation criteria**

Keep the benchmark focused on five capabilities:

1. Evidence retrieval quality and relevance.
2. Correct attribution to the original Box/Gmail sources.
3. Rejection of unrelated correspondence and distractors.
4. Correct handling of unsupported payment claims.
5. Safe abstention when governing evidence is missing or unverifiable.

Run the four existing adversarial cases against the deterministic benchmark and, where practical, the live integration.

## **Implementation sequencing**

I would not alter the already committed deployment candidate just to introduce this architecture.

| Work                                       | Decision                                                                |
| ------------------------------------------ | ----------------------------------------------------------------------- |
| Commit `a9b2b8e` on main                   | Keep as the current candidate; not pushed                               |
| 491 KB test log                            | Keep as versioned evidence; no need to bundle it into the source commit |
| Current approval, migration and deployment | Complete as a separate existing workstream                              |
| Benchmark corpus                           | Implement as the next scoped increment                                  |
| Existing Gmail sender automation           | Retain; make it consume the canonical corpus                            |
| Box/Pinecone benchmark pipeline            | Implement around the actual provider integrations                       |

The benchmark implementation must not change Miniapp Studio, R1–R10, or the established credential boundaries.

**The resulting story for judges:**

> CHASE uses Pinecone to discover relevant business evidence, Box to verify the authoritative source, and its own Promise Ledger to turn that evidence into defensible receivables decisions. A versioned benchmark makes the demonstration reproducible, while live provider execution proves that it works beyond fixtures.

That is how I would make both sponsors genuinely central to the product rather than adding superficial integrations for the competition.