package mcp

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/k7airos/kidstv/server/internal/api"
	"github.com/k7airos/kidstv/server/internal/config"
	"github.com/k7airos/kidstv/server/internal/progress"
)

func TestMCPFailClosedWithoutToken(t *testing.T) {
	_, err := NewServer(Options{Endpoint: "http://127.0.0.1:8097", Token: ""}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil {
		t.Fatalf("expected error when token is empty")
	}
}

func TestMCPStdioFullWorkflow(t *testing.T) {
	const secret = "mcp-test-secret-0123456789abcdef"
	dataDir := t.TempDir()
	store, err := progress.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := api.NewServer(config.Config{
		Addr:          ":0",
		PublicURL:     "http://example.local:8097",
		DemoDir:       filepath.Join("..", "..", "..", "examples", "demo-lesson"),
		DataDir:       dataDir,
		DefaultRoom:   "1001",
		AgentToken:    secret,
		AgentLeaseSec: 15,
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// Send a full MCP stdio JSON-RPC session
	lines := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"test","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_room_state","arguments":{"room_code":"1001"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"inject_card","arguments":{"room_code":"1001","title":"小互动","prompt":"点一点红苹果","answer_id":"apple","options":[{"id":"apple","label":"apple","emoji":"🍎"},{"id":"banana","label":"banana","emoji":"🍌"}]}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"speak_hint","arguments":{"room_code":"1001","text":"你真棒！","tone":"praise"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_learning_summary","arguments":{"room_code":"1001"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"release_control","arguments":{"room_code":"1001"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"list_events","arguments":{"room_code":"1001","since_seq":0}}}`,
	}

	var out bytes.Buffer
	mcpSrv, err := NewServer(Options{
		Endpoint:    ts.URL,
		Token:       secret,
		DefaultRoom: "1001",
		HTTPClient:  ts.Client(),
	}, strings.NewReader(strings.Join(lines, "\n")+"\n"), &out, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("new mcp server: %v", err)
	}
	if err := mcpSrv.Serve(); err != nil {
		t.Fatalf("mcp serve: %v", err)
	}

	respLines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(respLines) != 8 {
		t.Fatalf("expected 8 JSON-RPC responses (notification skipped), got %d:\n%s", len(respLines), out.String())
	}

	// Verify id=2 tools/list returns all 8 coarse tools
	var listResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(respLines[1]), &listResp); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	if len(listResp.Result.Tools) != 8 {
		t.Fatalf("expected 8 MCP tools, got %d", len(listResp.Result.Tools))
	}

	// Verify id=4 inject_card succeeded with ai_guided
	var injectResp struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(respLines[3]), &injectResp); err != nil {
		t.Fatal(err)
	}
	if injectResp.Result.IsError || !strings.Contains(injectResp.Result.Content[0].Text, `"ai_guided"`) {
		t.Fatalf("unexpected inject_card MCP result: %+v", injectResp)
	}

	// Verify id=7 release_control returned to autonomous
	var releaseResp struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(respLines[6]), &releaseResp); err != nil {
		t.Fatal(err)
	}
	if releaseResp.Result.IsError || !strings.Contains(releaseResp.Result.Content[0].Text, `"autonomous"`) {
		t.Fatalf("unexpected release_control MCP result: %+v", releaseResp)
	}

	// Verify id=8 list_events saw control.mode_changed
	var eventsResp struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(respLines[7]), &eventsResp); err != nil {
		t.Fatal(err)
	}
	if eventsResp.Result.IsError || !strings.Contains(eventsResp.Result.Content[0].Text, `"control.mode_changed"`) {
		t.Fatalf("expected control.mode_changed in list_events: %+v", eventsResp)
	}
}
