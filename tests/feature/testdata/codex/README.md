# Codex v0.4.0 schemas

Copies of https://schema.buildy.tw/ (source: github.com/ui8kit/contract `schemas/`, unchanged since tag
v0.4.0). The managed-mode API tests validate the `/api/v1` answers against them offline;
`MANAGED_LIVE_SCHEMAS=1 go test ./tests/feature -run TestManagedSchemasMatchTheLiveSite` checks that
the copies still equal the published files.
