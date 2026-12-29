package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/k7airos/kidstv/server/internal/config"
	"github.com/k7airos/kidstv/server/internal/events"
	"github.com/k7airos/kidstv/server/internal/progress"
	"github.com/k7airos/kidstv/server/internal/room"
)

func newAgentTestServer(t *testing.T, agentToken string) (*Server, *httptest.Server) {
	t.Helper()
	dataDir := t.TempDir()
	store, err := progress.Open(dataDir)
	if err != nil {
		t.Fatalf("open progress: %v", err)
	}
	cfg := config.Config{
		Addr:          ":0",
		PublicURL:     "http://example.local:8097",
		DemoDir:       filepath.Join("..", "..", "..", "examples", "demo-lesson"),
		DataDir:       dataDir,
		DefaultRoom:   "1001",
		AgentToken:    agentToken,
		AgentLeaseSec: 15,
		ClipTTLHours:  168,
	}
	srv, err := NewServer(cfg, store)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(func() {
		ts.Close()
		srv.Close()
	})
	return srv, ts
}

func doAgentReq(t *testing.T, method, url, token string, body interface{}) *http.Response {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	return resp
}

func TestAgentAuthFailClosedAndL1ZeroBarrier(t *testing.T) {
	// 1. No KIDSTV_AGENT_TOKEN configured -> all /api/v1/agent/* fail closed (503),
	// while L1 family routes (/tv, /c/1001, /api/progress/complete) work with zero auth.
	_, tsDisabled := newAgentTestServer(t, "")

	for _, ep := range []string{
		"/api/v1/agent/rooms/1001/state",
		"/api/v1/agent/rooms/1001/events",
		"/api/v1/agent/progress/summary",
		"/api/v1/agent/clips/clip_demo.webm",
	} {
		resp := doAgentReq(t, http.MethodGet, tsDisabled.URL+ep, "any-token", nil)
		resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when token unset for %s, got %d", ep, resp.StatusCode)
		}
	}

	// L1 routes stay zero-barrier and pass completely without any AI/token
	for _, ep := range []string{"/tv", "/c/1001", "/api/catalog/episodes?parent_id=demo-w01"} {
		resp, err := http.Get(tsDisabled.URL + ep)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("L1 route %s failed without token: err=%v resp=%v", ep, err, resp)
		}
		resp.Body.Close()
	}
	compResp, err := http.Post(
		tsDisabled.URL+"/api/progress/complete",
		"application/json",
		strings.NewReader(`{"lesson_key":"demo-colors-01","room_code":"1001","title":"Hello Colors","stars":3}`),
	)
	if err != nil || compResp.StatusCode != http.StatusOK {
		t.Fatalf("L1 progress complete failed: err=%v resp=%v", err, compResp)
	}
	compResp.Body.Close()

	// 2. Configured KIDSTV_AGENT_TOKEN -> missing/wrong token returns 401, valid returns 200
	const secret = "test-secret-token-32bytes-hex-0123456789abcdef"
	_, tsAuth := newAgentTestServer(t, secret)

	rNoAuth := doAgentReq(t, http.MethodGet, tsAuth.URL+"/api/v1/agent/rooms/1001/state", "", nil)
	rNoAuth.Body.Close()
	if rNoAuth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer, got %d", rNoAuth.StatusCode)
	}

	rBadAuth := doAgentReq(t, http.MethodGet, tsAuth.URL+"/api/v1/agent/rooms/1001/state", "wrong-token", nil)
	rBadAuth.Body.Close()
	if rBadAuth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong Bearer, got %d", rBadAuth.StatusCode)
	}

	rGoodAuth := doAgentReq(t, http.MethodGet, tsAuth.URL+"/api/v1/agent/rooms/1001/state", secret, nil)
	rGoodAuth.Body.Close()
	if rGoodAuth.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with valid Bearer, got %d", rGoodAuth.StatusCode)
	}
}

func TestAgentCommandsOptimisticLockLeaseAndTelemetry(t *testing.T) {
	const secret = "agent-test-token-abcdef0123456789"
	srv, ts := newAgentTestServer(t, secret)
	srv.Hub().SetDefaultLease(150 * time.Millisecond)

	// Connect a TV peer so we can observe WS broadcasts and emit card.tapped telemetry
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")
	tvConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/room/1001?role=tv", nil)
	if err != nil {
		t.Fatalf("tv ws dial: %v", err)
	}
	defer tvConn.Close()

	// Read initial room state
	resp := doAgentReq(t, http.MethodGet, ts.URL+"/api/v1/agent/rooms/1001/state", secret, nil)
	var state0 room.RoomInfo
	if err := json.NewDecoder(resp.Body).Decode(&state0); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if state0.ControlMode != room.ControlModeAutonomous {
		t.Fatalf("expected initial autonomous mode, got %s", state0.ControlMode)
	}

	// Inject card with matching expected_version
	cmdResp := doAgentReq(t, http.MethodPost, ts.URL+"/api/v1/agent/rooms/1001/commands", secret, map[string]interface{}{
		"command":          "inject_card",
		"expected_version": state0.StateVersion,
		"payload": map[string]interface{}{
			"card_id":   "ai_card_01",
			"title":     "AI 小互动",
			"prompt":    "点一点哪一个是月亮？",
			"answer_id": "moon",
			"options": []map[string]interface{}{
				{"id": "moon", "label": "moon", "emoji": "🌙"},
				{"id": "sun", "label": "sun", "emoji": "☀️"},
			},
		},
	})
	if cmdResp.StatusCode != http.StatusOK {
		t.Fatalf("inject_card status %d", cmdResp.StatusCode)
	}
	var cmdOut struct {
		OK   bool          `json:"ok"`
		Room room.RoomInfo `json:"room"`
	}
	if err := json.NewDecoder(cmdResp.Body).Decode(&cmdOut); err != nil {
		t.Fatal(err)
	}
	cmdResp.Body.Close()
	if !cmdOut.OK || cmdOut.Room.ControlMode != room.ControlModeAIGuided || cmdOut.Room.InjectedCard == nil {
		t.Fatalf("unexpected inject_card response: %+v", cmdOut)
	}

	// Stale expected_version must return 409 Conflict
	conflictResp := doAgentReq(t, http.MethodPost, ts.URL+"/api/v1/agent/rooms/1001/commands", secret, map[string]interface{}{
		"command":          "speak_hint",
		"expected_version": state0.StateVersion, // stale!
		"payload":          map[string]interface{}{"text": "加油！"},
	})
	conflictResp.Body.Close()
	if conflictResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on stale expected_version, got %d", conflictResp.StatusCode)
	}

	// Simulate TV sending card.tapped telemetry over WS
	if err := tvConn.WriteJSON(map[string]interface{}{
		"type": "telemetry.card_tapped",
		"payload": map[string]interface{}{
			"lesson_id":     "demo-colors-01",
			"activity_id":   "ai_card_01",
			"chosen_id":     "moon",
			"expected_id":   "moon",
			"correct":       true,
			"latency_ms":    850,
			"source_device": "tv",
			"injected":      true,
		},
	}); err != nil {
		t.Fatalf("tv write telemetry: %v", err)
	}

	// Upload a short speech clip via zero-barrier local route, verify download requires auth
	audioSample := []byte("RIFF-fake-wav-audio-payload")
	upResp, err := http.Post(
		ts.URL+"/api/rooms/1001/speech",
		"application/json",
		strings.NewReader(`{"audio_base64":"`+base64.StdEncoding.EncodeToString(audioSample)+`","ext":"wav","lesson_id":"demo-colors-01","activity_id":"act_1","duration_ms":900,"rms_peak":0.42,"transcript":"moon"}`),
	)
	if err != nil || upResp.StatusCode != http.StatusOK {
		t.Fatalf("speech upload failed: err=%v resp=%v", err, upResp)
	}
	var upOut struct {
		ClipID       string `json:"clip_id"`
		AudioClipURL string `json:"audio_clip_url"`
	}
	if err := json.NewDecoder(upResp.Body).Decode(&upOut); err != nil {
		t.Fatal(err)
	}
	upResp.Body.Close()

	// Clip download without token must fail (401)
	unauthClip := doAgentReq(t, http.MethodGet, ts.URL+upOut.AudioClipURL, "", nil)
	unauthClip.Body.Close()
	if unauthClip.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated clip download, got %d", unauthClip.StatusCode)
	}

	// Clip download with valid token succeeds
	authClip := doAgentReq(t, http.MethodGet, ts.URL+upOut.AudioClipURL, secret, nil)
	gotClip := make([]byte, len(audioSample)+16)
	n, _ := authClip.Body.Read(gotClip)
	authClip.Body.Close()
	if authClip.StatusCode != http.StatusOK || !bytes.Equal(gotClip[:n], audioSample) {
		t.Fatalf("clip download mismatch: status=%d data=%q", authClip.StatusCode, string(gotClip[:n]))
	}

	// Wait for 150ms lease expiry -> watchdog expires back to autonomous
	time.Sleep(220 * time.Millisecond)
	srv.Hub().ExpireLeases(time.Now().UTC())

	stateAfter := doAgentReq(t, http.MethodGet, ts.URL+"/api/v1/agent/rooms/1001/state", secret, nil)
	var afterInfo room.RoomInfo
	_ = json.NewDecoder(stateAfter.Body).Decode(&afterInfo)
	stateAfter.Body.Close()
	if afterInfo.ControlMode != room.ControlModeAutonomous || afterInfo.InjectedCard != nil {
		t.Fatalf("expected auto rollback to autonomous after lease expiry, got %+v", afterInfo)
	}

	// Verify events list contains card.tapped, speech.recorded, and control.mode_changed
	evResp := doAgentReq(t, http.MethodGet, ts.URL+"/api/v1/agent/rooms/1001/events?since=0&limit=50", secret, nil)
	var evOut struct {
		Events []events.Event `json:"events"`
	}
	_ = json.NewDecoder(evResp.Body).Decode(&evOut)
	evResp.Body.Close()
	seen := map[string]bool{}
	for _, ev := range evOut.Events {
		seen[ev.Type] = true
	}
	for _, want := range []string{"card.tapped", "speech.recorded", "control.mode_changed"} {
		if !seen[want] {
			t.Fatalf("expected event %q in %+v", want, evOut.Events)
		}
	}

	// Progress summary endpoint reflects interaction metrics
	sumResp := doAgentReq(t, http.MethodGet, ts.URL+"/api/v1/agent/progress/summary?room_code=1001", secret, nil)
	var sumOut struct {
		Stats events.SummaryStats `json:"interaction_stats"`
	}
	_ = json.NewDecoder(sumResp.Body).Decode(&sumOut)
	sumResp.Body.Close()
	if sumOut.Stats.CardTapCount < 1 || sumOut.Stats.SpeechCount < 1 {
		t.Fatalf("unexpected summary stats: %+v", sumOut.Stats)
	}
}

func TestAgentSSEMilestonesOnly(t *testing.T) {
	const secret = "sse-token-9876543210"
	srv, ts := newAgentTestServer(t, secret)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/agent/rooms/1001/events/stream?milestones_only=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("sse connect: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 SSE, got %d", resp.StatusCode)
	}

	// Emit one non-milestone and one milestone event
	go func() {
		time.Sleep(80 * time.Millisecond)
		_, _ = srv.Events().Append(events.Event{RoomCode: "1001", Type: "card.tapped", SourceDevice: "tv"})
		_, _ = srv.Events().Append(events.Event{RoomCode: "1001", Type: "lesson.completed", SourceDevice: "tv"})
	}()

	scanner := bufio.NewScanner(resp.Body)
	gotEvent := ""
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			gotEvent = strings.TrimPrefix(line, "event: ")
			break
		}
	}
	if gotEvent != "lesson.completed" {
		t.Fatalf("expected milestone-only SSE to deliver lesson.completed, got %q", gotEvent)
	}
}
