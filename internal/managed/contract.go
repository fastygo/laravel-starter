package managed

import (
	_ "embed"
	"encoding/json"
	"slices"
	"sync"
)

// The ui8kit/contract documents this add-on serves, vendored in internal/managed/contract
// (scripts/contract-sync.sh <commit> moves the pin): openapi.json and mcp-tools.json, embedded and
// parsed once. The Rust twin is crates/managed/src/contract.rs.

//go:embed contract/openapi.json
var openapiJSON []byte

//go:embed contract/mcp-tools.json
var mcpToolsJSON []byte

// commercePaths are the routes of a commerce site (orders:read); this starter has none yet.
var commercePaths = []string{"/orders", "/orders/{id}"}

// contractOpenAPI is the contract's OpenAPI document as this site serves it: servers = /api/v1,
// no order routes.
var contractOpenAPI = sync.OnceValue(func() map[string]any {
	doc := map[string]any{}
	_ = json.Unmarshal(openapiJSON, &doc)
	doc["servers"] = []map[string]any{{"url": Prefix}}
	if paths, ok := doc["paths"].(map[string]any); ok {
		for _, p := range commercePaths {
			delete(paths, p)
		}
	}
	return doc
})

// contractMCPTools is the contract's MCP tools manifest as this site serves it: the tools POST /mcp
// implements (the pinned buildytech/mcp contract), without the proposed part.
var contractMCPTools = sync.OnceValue(func() map[string]any {
	doc := map[string]any{}
	_ = json.Unmarshal(mcpToolsJSON, &doc)
	delete(doc, "proposed")
	served := []string{}
	for _, t := range Tools() {
		served = append(served, t.Name)
	}
	if tools, ok := doc["tools"].([]any); ok {
		kept := []any{}
		for _, t := range tools {
			if m, ok := t.(map[string]any); ok && slices.Contains(served, m["name"].(string)) {
				kept = append(kept, t)
			}
		}
		doc["tools"] = kept
	}
	return doc
})
