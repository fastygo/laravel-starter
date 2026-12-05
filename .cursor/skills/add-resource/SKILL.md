---
name: add-resource
description: Add an admin resource (form, table, filters, policy) to a preset.
---
1. Migration in `database/migrations` (add-only) and seed rows in `database/seeders` if needed.
2. In the preset's `Panel(p *admin.Panel)`: `p.Add(admin.NewResource("slug").WithIcon(…).InGroup(…)…)`
   with fields from `internal/admin/schema.go` (`NewField`, `SelectField`, `SlugField`,
   `RelationField`, `RelationManyField`, `.Req()`, `.WithHelp()`).
3. Check the policy in `internal/admin/policy.go` (editor vs admin).
4. Tests in `tests/feature/admin_test.go`: index 200, create, validation errors, editor rights.
5. `scripts/smoke.sh` visits every resource; run `make smoke-all`.
