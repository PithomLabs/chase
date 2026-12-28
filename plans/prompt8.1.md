**Option 1 — Files + adapter + harness (Recommended).**

Make `demo-corpus/` canonical, refactor sender automation to consume it, and implement the deterministic benchmark runner scoring all five capabilities and four adversarial cases locally.

Keep live Box, Pinecone, Gmail integration and the pending approval/deployment workstream separate. Do not expand this increment into live benchmark execution.


## prompt

one more requirement if this makes sense: I would like this benchmark to be customizable so that we or other end users can build their own more relatively complex corpus scenarios so it is a flexible dynamic benchmark on its own, agree?


## answer

**Yes, I strongly agree.** In fact, I would make this an explicit product-design requirement: CHASE's benchmark should be a reusable, customizable benchmark framework, not a one-off Acme Studio test suite.

I would add this requirement to Option 1, with one scope constraint: build a **data-driven benchmark engine**, not a full benchmark-authoring platform.

### **What end users should be able to customize**

- **Business scenarios:** freelancers, agencies, consultancies, different industries and invoice situations.
- **Corpus size and complexity:** correspondence, multiple conversations, documents, clients, invoices and projects.
- **Relationships:** which messages and documents belong to which cases, and how evidence relates.
- **Retrieval challenges:** ambiguous questions, distractors, conflicting information, missing evidence and multi-hop reasoning.
- **Evaluation criteria:** expected findings, evidence references, decision outcomes and adversarial cases.

### **Architectural requirement**

Make scenarios declarative and schema-driven:

```plaintext
benchmarks/
├── schema/
├── templates/
└── scenarios/
    ├── acme-invoice-dispute/
    │   ├── scenario.yaml
    │   ├── manifest.yaml
    │   ├── correspondence/
    │   ├── documents/
    │   └── evaluation/
    └── user-custom-scenario/
        └── ...
```

The benchmark runner must not hardcode Acme Studio, 14 messages, five threads, four documents, or four adversarial cases.

Provide schema validation, deterministic hashing, reproducible execution, extensible scoring, and strict runtime/evaluation isolation.

Users should be able to create ordinary scenarios by supplying files and configuration, without writing Go code. Avoid arbitrary executable plugins in this increment.

**My recommendation: approve this as a first-class requirement.** The Acme scenario becomes the first reference benchmark, while the underlying engine becomes reusable by CHASE and other users. This gives us a much more valuable capability than a competition-specific demo.