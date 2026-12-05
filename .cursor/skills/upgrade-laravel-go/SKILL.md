---
name: upgrade-laravel-go
description: Upgrade go.laravel.com and keep the gaps list honest.
---
1. Read the laravel/go release notes for the new version.
2. `go get go.laravel.com@vX.Y.Z && go mod tidy` (Dependabot ignores go.laravel.com on purpose).
3. Grep the module source for every API the starter uses that changed; never guess a signature.
4. `make verify`; fix breakages in `bootstrap/`, `internal/boot/`, `services/` first.
5. Re-check each row of `docs/laravel-go-gaps.md`: remove workarounds that are no longer needed.
6. Update `CHANGELOG.md` and the version note in `README.md`.
