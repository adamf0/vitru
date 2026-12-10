package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPServer_HandshakeToolsAndResources(t *testing.T) {
	projDir := filepath.Join(t.TempDir(), "mcpapp")

	requests := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"test","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"vitru_init","arguments":{"arch":"mvc","project":"example.com/mcpapp","swagger":true}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"vitru_create_module","arguments":{"module":"account","init":"crud","attribute":"nama:string,email:string"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"vitru_project_overview","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"vitru_module_map","arguments":{"module":"account"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"vitru_list_routes","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"resources/read","params":{"uri":"vitru://project"}}`,
		`{"jsonrpc":"2.0","id":11,"method":"resources/read","params":{"uri":"vitru://swagger"}}`,
		`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"vitru_migrate","arguments":{"arch":"modular","apply":false}}}`,
	}

	var out bytes.Buffer
	srv := NewServer(projDir)
	if err := srv.Serve(strings.NewReader(strings.Join(requests, "\n")+"\n"), &out); err != nil {
		t.Fatalf("Serve failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	// 13 inputs minus 1 notification = 12 responses
	if len(lines) != 12 {
		t.Fatalf("expected 12 JSON-RPC responses, got %d:\n%s", len(lines), out.String())
	}

	byID := map[int]map[string]any{}
	for _, l := range lines {
		var msg map[string]any
		if err := json.Unmarshal([]byte(l), &msg); err != nil {
			t.Fatalf("invalid JSON response %q: %v", l, err)
		}
		if msg["error"] != nil {
			t.Fatalf("unexpected RPC error in line %s", l)
		}
		id := int(msg["id"].(float64))
		byID[id] = msg["result"].(map[string]any)
	}

	// Verify initialize
	if byID[1]["protocolVersion"] != "2024-11-05" {
		t.Fatalf("unexpected protocolVersion: %+v", byID[1])
	}
	// Verify tools/list has all 12 tools
	tools := byID[3]["tools"].([]any)
	if len(tools) != 12 {
		t.Fatalf("expected 12 tools, got %d", len(tools))
	}
	// Verify resources/list has 2 resources
	resources := byID[4]["resources"].([]any)
	if len(resources) != 2 {
		t.Fatalf("expected 2 resources, got %d", len(resources))
	}
	// Verify project overview tool response contains account + mvc + swagger
	ovText := byID[7]["content"].([]any)[0].(map[string]any)["text"].(string)
	for _, want := range []string{"example.com/mcpapp", `"mvc"`, `"account"`, `"swagger": true`} {
		if !strings.Contains(ovText, want) {
			t.Fatalf("overview missing %q:\n%s", want, ovText)
		}
	}
	// Verify module map contains exact file paths and clean integrity
	mmText := byID[8]["content"].([]any)[0].(map[string]any)["text"].(string)
	for _, want := range []string{"internal/account/models/Account.go", "internal/account/controllers/http/Http.go", `"clean": true`} {
		if !strings.Contains(mmText, want) {
			t.Fatalf("module map missing %q:\n%s", want, mmText)
		}
	}
	// Verify vitru://swagger resource returns valid OpenAPI 3.0.3 JSON
	swagText := byID[11]["contents"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(swagText, `"openapi": "3.0.3"`) || !strings.Contains(swagText, `"/account"`) {
		t.Fatalf("unexpected swagger resource:\n%s", swagText)
	}
	// Verify migrate preview returns preview file without mutating
	migText := byID[12]["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(migText, `"PreviewFile": "migration-preview.md"`) || !strings.Contains(migText, `"Applied": false`) {
		t.Fatalf("unexpected migrate preview result:\n%s", migText)
	}

	// Manually add a new Go domain file, then call vitru_sync + vitru_project_overview over MCP.
	manualDom := filepath.Join(projDir, "internal", "models", "ManualItem.go")
	if err := os.MkdirAll(filepath.Dir(manualDom), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manualDom, []byte("package models\n\ntype ManualItem struct {\n\tTitle string\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	syncReqs := strings.Join([]string{
		`{"jsonrpc":"2.0","id":20,"method":"tools/call","params":{"name":"vitru_sync","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"vitru_project_overview","arguments":{}}}`,
	}, "\n") + "\n"
	var out2 bytes.Buffer
	if err := srv.Serve(strings.NewReader(syncReqs), &out2); err != nil {
		t.Fatalf("Serve sync failed: %v", err)
	}
	if !strings.Contains(out2.String(), "ManualItem") || !strings.Contains(out2.String(), `\"changed\": true`) {
		t.Fatalf("expected vitru_sync + overview to detect ManualItem:\n%s", out2.String())
	}
}
