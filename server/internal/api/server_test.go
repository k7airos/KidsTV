package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/k7airos/kidstv/server/internal/config"
	"github.com/k7airos/kidstv/server/internal/progress"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := progress.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open progress: %v", err)
	}
	cfg := config.Config{
		Addr:        ":0",
		PublicURL:   "http://example.local:8097",
		DemoDir:     filepath.Join("..", "..", "..", "examples", "demo-lesson"),
		DataDir:     t.TempDir(),
		DefaultRoom: "1001",
	}
	srv, err := NewServer(cfg, store)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return httptest.NewServer(srv)
}

func TestDemoCatalogManifestProgressAndQR(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	// Health
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("healthz failed: err=%v status=%v", err, resp)
	}
	resp.Body.Close()

	// Catalog episodes in demo mode
	resp, err = http.Get(ts.URL + "/api/catalog/episodes?parent_id=demo-w01")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("episodes failed: %v", err)
	}
	var epResp struct {
		Episodes []EpisodeDTO `json:"episodes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&epResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(epResp.Episodes) != 1 || !epResp.Episodes[0].HasLesson {
		t.Fatalf("expected 1 demo interactive episode, got %+v", epResp.Episodes)
	}

	// Manifest + asset fetch
	resp, err = http.Get(ts.URL + epResp.Episodes[0].ManifestURL)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("manifest fetch failed: %v", err)
	}
	resp.Body.Close()

	resp, err = http.Get(ts.URL + "/api/lessons/demo-colors-01/assets/cards/red.svg")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("svg asset fetch failed: %v", err)
	}
	resp.Body.Close()

	// QR SVG
	resp, err = http.Get(ts.URL + "/api/rooms/1001/qr.svg")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("qr svg failed: %v", err)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "image/svg+xml") {
		t.Fatalf("unexpected qr content-type: %s", ct)
	}
	resp.Body.Close()

	// Complete progress
	body := bytes.NewBufferString(`{"lesson_key":"demo-colors-01","title":"Hello Colors","stars":3,"sticker_id":"demo_rainbow_01"}`)
	resp, err = http.Post(ts.URL+"/api/progress/complete", "application/json", body)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("progress complete failed: %v", err)
	}
	resp.Body.Close()

	// Embedded TV & Companion HTML pages
	for _, p := range []string{"/tv", "/c/1001"} {
		r, err := http.Get(ts.URL + p)
		if err != nil || r.StatusCode != 200 {
			t.Fatalf("GET %s failed: %v", p, err)
		}
		r.Body.Close()
	}
}

func TestWebSocketRoomSync(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")
	tvConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/room/2026?role=tv", nil)
	if err != nil {
		t.Fatalf("tv ws dial: %v", err)
	}
	defer tvConn.Close()

	// TV broadcasts state.sync
	if err := tvConn.WriteJSON(map[string]interface{}{
		"type": "state.sync",
		"payload": map[string]interface{}{
			"phase":      "activity",
			"lesson_key": "demo-colors-01",
		},
	}); err != nil {
		t.Fatalf("tv write state.sync: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	// Companion connects and should receive initial state.sync snapshot
	compConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/room/2026?role=companion", nil)
	if err != nil {
		t.Fatalf("companion ws dial: %v", err)
	}
	defer compConn.Close()

	_ = compConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	gotSync := false
	for i := 0; i < 3; i++ {
		var msg map[string]interface{}
		if err := compConn.ReadJSON(&msg); err != nil {
			t.Fatalf("companion read: %v", err)
		}
		if msg["type"] == "state.sync" {
			gotSync = true
			break
		}
	}
	if !gotSync {
		t.Fatalf("companion did not receive initial state.sync snapshot")
	}

	// Companion sends activity.speak_detected and TV receives it
	if err := compConn.WriteJSON(map[string]interface{}{
		"type":    "activity.speak_detected",
		"payload": map[string]interface{}{"activity_id": "act_speak_red", "source": "tap_button"},
	}); err != nil {
		t.Fatalf("companion write: %v", err)
	}

	_ = tvConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	gotSpeak := false
	for i := 0; i < 4; i++ {
		var msg map[string]interface{}
		if err := tvConn.ReadJSON(&msg); err != nil {
			t.Fatalf("tv read: %v", err)
		}
		if msg["type"] == "activity.speak_detected" {
			gotSpeak = true
			break
		}
	}
	if !gotSpeak {
		t.Fatalf("tv did not receive companion activity.speak_detected")
	}
}
