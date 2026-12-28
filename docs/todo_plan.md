**Option 1 — Typed Go assertion kinds.**

Use declarative YAML to select from a versioned, extensible set of typed assertions, for example:

- `evidence_cited`
- `distractor_excluded`
- `invoice_state_equals`
- `abstained_with_reason`
- `source_version_verified`
- `tenant_isolation_enforced`

Go implements and validates each assertion kind; YAML supplies its scenario-specific parameters and expected values.

This keeps evaluation deterministic, type-safe, and secure without introducing a custom expression language.

**Important:** Design the assertion registry to be extensible. Adding a new scenario should require configuration only; adding a genuinely new evaluation capability can require a small Go implementation.