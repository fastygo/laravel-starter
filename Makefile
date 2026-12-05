# FastyGo Laravel starter. `make verify` is the one command to run before you finish.
PRESET ?= corporate
PORT   ?= 8000

.PHONY: help dev run build test race coverage lint fmt vet css ui8px smoke smoke-all postgres verify clean-data

help: ## Show targets
	@awk -F':.*## ' '/^[a-z-]+:.*## / { printf "  %-10s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

dev: ## Dev server on 127.0.0.1:$(PORT) for $(PRESET) (data in storage/app)
	go run . dev --preset $(PRESET) --port $(PORT)

build: ## Build ./site (one binary: views, CSS, JS and migrations embedded)
	CGO_ENABLED=0 go build -trimpath -o site .

test: ## Unit and feature tests
	go test ./...

race: ## Tests with the race detector
	go test -race -count=1 ./...

coverage: ## Race tests with coverage floors (scripts/coverage.sh)
	scripts/coverage.sh

fmt: ## Format our Go code (internal/ui8kit is the installed kit: never edited)
	gofmt -w $$(go list -f '{{.Dir}}' ./... | grep -v /internal/ui8kit)

vet: ## go vet + staticcheck
	go vet ./...
	staticcheck $$(go list ./... | grep -v /internal/ui8kit)

css: ## Rebuild resources/public/site.css (TAILWIND=/path/to/tailwindcss v4)
	scripts/css.sh

ui8px: ## ui8px gate on resources/views
	scripts/ui8px.sh

postgres: ## Tests, smoke and schema parity on a real PostgreSQL (PGHOST PGPORT PGUSER PGPASSWORD; needs CREATEDB)
	scripts/postgres.sh

smoke: build ## Smoke test one preset (PRESET=shop)
	BIN=./site scripts/smoke.sh $(PRESET)

smoke-all: build ## Smoke test every preset
	for p in corporate blog shop crm kanban; do BIN=./site scripts/smoke.sh $$p || exit 1; done

verify: ## Everything CI checks
	scripts/verify.sh

clean-data: ## Delete the local dev data (database, media, app key)
	rm -rf storage/app/database.sqlite* storage/app/app.key storage/app/media
