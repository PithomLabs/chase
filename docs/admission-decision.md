# P2-07 admission requirement decision

## Question

Does the actual Miniapp Studio v0.2.12 Go API v3 deployment path require
`miniapp.json` and `// admit:allow` annotations for CHASE?

## Source evidence

- `admit.Verify` requires non-empty manifest bytes and source dir:
  `admit/verify.go` (`VerifyRequest.Manifest`, `len(req.Manifest) == 0` refusal at
  the input gate).
- `admit.Check` reads `miniapp.json` from the application directory:
  `admit/admit.go` (`os.ReadFile(filepath.Join(appDir, "miniapp.json")`).
- `docs/architecture/api-v3-authoring.md` states registrations are mirrored into
  `miniapp.json`'s declared contract by derivation and that mismatch or omission
  fails closed.
- `deploy.Bundle.Build` / `shipGoSnapshot` treats a workspace with no
  `miniapp.json` as a spec-only workspace and does not ship Go source; a Go
  workspace shipped through that bundle path needs `miniapp.json` plus the
  recorded admission snapshot (`.studio/validation.json`).
- `admit/v3register.go` requires operation names as string literals and
  statically resolvable `Spec`/capability declarations, with import annotations
  for non-SDK Studio packages.

## Decision

The current CHASE runtime and local verification path is a **standalone
Role-2b Go host**: `cmd/chase-core` composes the published Miniapp Studio
libraries directly (`execa`, `execb`, `fx`, `minirun`, `pgstore`, `t1`). It does
**not** call `admit.Verify`, `admit.Check`, or `deploy.Bundle`, and the Taskfile
has no Studio bundle admission step. Therefore `miniapp.json` and admission
annotations are **not required for the current runtime/local path** and are not
added speculatively.

If CHASE is later packaged or deployed through Miniapp Studio's
`admit.Verify`/`deploy.Bundle` admission pipeline, this gate becomes applicable:
the workspace must then add a valid `miniapp.json`, required import annotations,
and an admission check target, and its registrations must satisfy
`admit/v3register.go`'s literal/static rules. That is a deployment-path change,
not part of the current standalone host.

This conclusion will be revisited if the actual live deployment selects the
Studio bundle path; it does not weaken any live security gate.
