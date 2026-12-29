package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	ServerName      = "kidstv-mcp"
	ServerVersion   = "0.2.0"
	ProtocolVersion = "2024-11-05"
)

// Options configures the zero-dependency stdio MCP bridge to a KidsTV Companion Engine.
type Options struct {
	Endpoint    string
	Token       string
	DefaultRoom string
	HTTPClient  *http.Client
}

// Server serves standard MCP JSON-RPC 2.0 requests over stdio (newline-delimited JSON).
type Server struct {
	endpoint    string
	token       string
	defaultRoom string
	httpClient  *http.Client
	in          io.Reader
	out         io.Writer
	errOut      io.Writer
}

// NewServer constructs a fail-closed MCP stdio server (rejecting empty tokens).
func NewServer(opts Options, in io.Reader, out, errOut io.Writer) (*Server, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(opts.Endpoint), "/")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:8097"
	}
	token := strings.TrimSpace(opts.Token)
	if token == "" {
		return nil, errors.New("KIDSTV_AGENT_TOKEN (--token) is required for kidstv-server mcp")
	}
	roomCode := strings.TrimSpace(opts.DefaultRoom)
	if roomCode == "" {
		roomCode = "1001"
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	if errOut == nil {
		errOut = io.Discard
	}
	return &Server{
		endpoint:    endpoint,
		token:       token,
		defaultRoom: roomCode,
		httpClient:  hc,
		in:          in,
		out:         out,
		errOut:      errOut,
	}, nil
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// Serve runs the JSON-RPC stdio loop until EOF.
func (s *Server) Serve() error {
	scanner := bufio.NewScanner(s.in)
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	enc := json.NewEncoder(s.out)
	enc.SetEscapeHTML(false)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}
		// Notifications have no id and expect no response.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		resp := s.handleRequest(req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *Server) handleRequest(req rpcRequest) rpcResponse {
	resp := rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
	}
	switch req.Method {
	case "initialize":
		proto := ProtocolVersion
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &params) == nil {
			if params.ProtocolVersion == "2024-11-05" || params.ProtocolVersion == "2025-03-26" {
				proto = params.ProtocolVersion
			}
		}
		resp.Result = map[string]interface{}{
			"protocolVersion": proto,
			"capabilities": map[string]interface{}{
				"tools": map[string]interface{}{},
			},
			"serverInfo": map[string]interface{}{
				"name":    ServerName,
				"version": ServerVersion,
			},
		}
	case "ping":
		resp.Result = map[string]interface{}{}
	case "tools/list":
		resp.Result = map[string]interface{}{
			"tools": s.toolDefinitions(),
		}
	case "tools/call":
		var params struct {
			Name      string                 `json:"name"`
			Arguments map[string]interface{} `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "invalid tools/call params: " + err.Error()}
			return resp
		}
		if params.Arguments == nil {
			params.Arguments = map[string]interface{}{}
		}
		text, isErr := s.callTool(params.Name, params.Arguments)
		resp.Result = map[string]interface{}{
			"content": []map[string]string{
				{"type": "text", "text": text},
			},
			"isError": isErr,
		}
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return resp
}

func (s *Server) toolDefinitions() []toolDefinition {
	roomProp := map[string]interface{}{
		"type":        "string",
		"description": "4-digit family room code (defaults to 1001)",
	}
	versionProp := map[string]interface{}{
		"type":        "integer",
		"description": "Optional optimistic-lock state_version from get_room_state; returns 409 on conflict",
	}
	return []toolDefinition{
		{
			Name:        "get_room_state",
			Description: "Inspect the room's current TV/Companion peers, state_version, control_mode (autonomous or ai_guided), ai_lease_until, injected_card, and live lesson stage.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"room_code": roomProp,
				},
			},
		},
		{
			Name:        "list_events",
			Description: "Query structured InteractionEvent history (lesson.started, video.cut_reached, card.tapped, speech.recorded, book.hotspot_tapped, lesson.completed, control.mode_changed) by cursor seq.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"room_code":       roomProp,
					"since_seq":       map[string]interface{}{"type": "integer", "description": "Return events strictly after this seq"},
					"limit":           map[string]interface{}{"type": "integer", "description": "Max events to return (default 50, max 500)"},
					"milestones_only": map[string]interface{}{"type": "boolean", "description": "Only return milestone events to minimize token usage"},
				},
			},
		},
		{
			Name:        "start_lesson",
			Description: "Start a lesson on the TV by episode_index or lesson_key (optionally skipping directly into the interactive stage).",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"room_code":        roomProp,
					"lesson_key":       map[string]interface{}{"type": "string", "description": "Lesson key such as demo-colors-01 or jf_<itemId>"},
					"episode_index":    map[string]interface{}{"type": "integer", "description": "0-based episode index in the currently loaded TV folder"},
					"skip_video":       map[string]interface{}{"type": "boolean", "description": "If true, enter interactive activities directly"},
					"expected_version": versionProp,
				},
			},
		},
		{
			Name:        "set_stage",
			Description: "Move the TV interactive stage to browsing, a specific activity_index/book_page, or celebration.",
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"phase"},
				"properties": map[string]interface{}{
					"room_code":        roomProp,
					"phase":            map[string]interface{}{"type": "string", "enum": []string{"browsing", "activity", "celebration"}},
					"activity_index":   map[string]interface{}{"type": "integer", "description": "0-based activity index when phase=activity"},
					"book_page":        map[string]interface{}{"type": "integer", "description": "0-based picture book page index when activity is picture_book"},
					"expected_version": versionProp,
				},
			},
		},
		{
			Name:        "inject_card",
			Description: "Inject a clean, temporary child-friendly interactive card across TV and Companion (sets ai_guided with 15s heartbeat lease; answering logs card.tapped and returns to the lesson).",
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"prompt"},
				"properties": map[string]interface{}{
					"room_code":     roomProp,
					"card_id":       map[string]interface{}{"type": "string", "description": "Optional stable card id"},
					"title":         map[string]interface{}{"type": "string", "description": "Short Chinese/English card badge title"},
					"prompt":        map[string]interface{}{"type": "string", "description": "Main child-friendly prompt text"},
					"word":          map[string]interface{}{"type": "string", "description": "Optional featured English word"},
					"zh":            map[string]interface{}{"type": "string", "description": "Optional Chinese hint"},
					"options":       map[string]interface{}{"type": "array", "description": "Up to 4 tap options [{id, label, emoji?, image?}]", "items": map[string]interface{}{"type": "object"}},
					"answer_id":     map[string]interface{}{"type": "string", "description": "Optional expected option id for grading"},
					"audio_url":     map[string]interface{}{"type": "string", "description": "Optional local /api/... audio clip to play"},
					"allow_dismiss": map[string]interface{}{"type": "boolean", "description": "Allow dismissing card back to lesson (default true)"},
					"expected_version": versionProp,
				},
			},
		},
		{
			Name:        "speak_hint",
			Description: "Show a gentle non-blocking hint toast across TV and Companion (with optional local audio_url) and renew the 15s AI lease.",
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"text"},
				"properties": map[string]interface{}{
					"room_code":        roomProp,
					"text":             map[string]interface{}{"type": "string", "description": "Short warm encouragement or hint text"},
					"tone":             map[string]interface{}{"type": "string", "enum": []string{"encourage", "guide", "praise"}},
					"duration_ms":      map[string]interface{}{"type": "integer", "description": "Display duration in milliseconds (1500..12000)"},
					"audio_url":        map[string]interface{}{"type": "string", "description": "Optional local /api/... audio URL"},
					"expected_version": versionProp,
				},
			},
		},
		{
			Name:        "release_control",
			Description: "Immediately return the room from ai_guided back to L1 autonomous mode and dismiss any temporary injected card.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"room_code":        roomProp,
					"expected_version": versionProp,
				},
			},
		},
		{
			Name:        "get_learning_summary",
			Description: "Fetch overall learning progress (stars, stickers, completed lessons) combined with interaction accuracy and response latency stats.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"room_code": roomProp,
				},
			},
		},
	}
}

func (s *Server) callTool(name string, args map[string]interface{}) (string, bool) {
	roomCode := s.resolveRoom(args)

	switch name {
	case "get_room_state":
		return s.doAgentRequest(http.MethodGet, "/api/v1/agent/rooms/"+url.PathEscape(roomCode)+"/state", nil)

	case "list_events":
		q := url.Values{}
		if v, ok := argInt64(args, "since_seq"); ok && v > 0 {
			q.Set("since", strconv.FormatInt(v, 10))
		}
		if v, ok := argInt64(args, "limit"); ok && v > 0 {
			q.Set("limit", strconv.FormatInt(v, 10))
		}
		if b, ok := args["milestones_only"].(bool); ok && b {
			q.Set("milestones_only", "1")
		}
		path := "/api/v1/agent/rooms/" + url.PathEscape(roomCode) + "/events"
		if qs := q.Encode(); qs != "" {
			path += "?" + qs
		}
		return s.doAgentRequest(http.MethodGet, path, nil)

	case "start_lesson", "set_stage", "inject_card", "speak_hint", "release_control":
		payload := map[string]interface{}{}
		for k, v := range args {
			if k == "room_code" || k == "expected_version" {
				continue
			}
			payload[k] = v
		}
		expectedVer, _ := argInt64(args, "expected_version")
		body := map[string]interface{}{
			"command":          name,
			"expected_version": expectedVer,
			"payload":          payload,
		}
		return s.doAgentRequest(http.MethodPost, "/api/v1/agent/rooms/"+url.PathEscape(roomCode)+"/commands", body)

	case "get_learning_summary":
		path := "/api/v1/agent/progress/summary"
		if rc, ok := args["room_code"].(string); ok && strings.TrimSpace(rc) != "" {
			path += "?room_code=" + url.QueryEscape(strings.TrimSpace(rc))
		}
		return s.doAgentRequest(http.MethodGet, path, nil)

	default:
		return fmt.Sprintf(`{"error":"unknown tool: %s"}`, name), true
	}
}

func (s *Server) doAgentRequest(method, path string, body interface{}) (string, bool) {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error()), true
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, s.endpoint+path, bodyReader)
	if err != nil {
		return fmt.Sprintf(`{"error":%q}`, err.Error()), true
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Sprintf(`{"error":%q}`, err.Error()), true
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return fmt.Sprintf(`{"error":%q}`, err.Error()), true
	}
	pretty := bytes.NewBuffer(nil)
	if json.Indent(pretty, rawResp, "", "  ") == nil {
		return pretty.String(), resp.StatusCode >= 400
	}
	return string(rawResp), resp.StatusCode >= 400
}

func (s *Server) resolveRoom(args map[string]interface{}) string {
	if v, ok := args["room_code"].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return s.defaultRoom
}

func argInt64(args map[string]interface{}, key string) (int64, bool) {
	v, ok := args[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int:
		return int64(n), true
	case int64:
		return n, true
	case json.Number:
		parsed, err := n.Int64()
		return parsed, err == nil
	default:
		return 0, false
	}
}
