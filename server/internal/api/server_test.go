package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/k7airos/kidstv/server/internal/config"
	"github.com/k7airos/kidstv/server/internal/jellyfin"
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

func TestEnrichEpisodePrefersSidecarCoverAndFallsBack(t *testing.T) {
	store, err := progress.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open progress: %v", err)
	}
	srv, err := NewServer(config.Config{Addr: ":0", DefaultRoom: "1001"}, store)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	weekDir := t.TempDir()
	epWithCover := filepath.Join(weekDir, "01.mp4")
	sidecar1 := filepath.Join(weekDir, ".lesson", "01")
	if err := os.MkdirAll(sidecar1, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest1 := `{"schema_version":1,"lesson_id":"t/01","title":"Ep 01","cover":"cover.webp","media":{"relative_path":"01.mp4","video_cut_sec":10,"duration_sec":20},"activities":[{"id":"a1","type":"speak_card","word":"sun"}],"reward":{"stars":3}}`
	if err := os.WriteFile(filepath.Join(sidecar1, "manifest.json"), []byte(manifest1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidecar1, "cover.webp"), []byte("RIFFfakewebp"), 0o644); err != nil {
		t.Fatal(err)
	}

	dto1 := srv.enrichEpisode(jellyfin.Episode{
		ID:       "item01",
		Name:     "01",
		HostPath: epWithCover,
		ImageURL: "http://jf.local/Items/item01/Images/Primary",
	})
	wantURL := "/api/lessons/jf_item01/assets/cover.webp"
	if dto1.ImageURL != wantURL {
		t.Fatalf("expected sidecar cover %q, got %q", wantURL, dto1.ImageURL)
	}

	// Episode with manifest but no cover.webp should fall back to Jellyfin ImageURL
	epNoCover := filepath.Join(weekDir, "02.mp4")
	sidecar2 := filepath.Join(weekDir, ".lesson", "02")
	if err := os.MkdirAll(sidecar2, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest2 := `{"schema_version":1,"lesson_id":"t/02","title":"Ep 02","media":{"relative_path":"02.mp4","video_cut_sec":10,"duration_sec":20},"activities":[{"id":"a1","type":"speak_card","word":"moon"}],"reward":{"stars":3}}`
	if err := os.WriteFile(filepath.Join(sidecar2, "manifest.json"), []byte(manifest2), 0o644); err != nil {
		t.Fatal(err)
	}
	fallbackJF := "http://jf.local/Items/item02/Images/Primary"
	dto2 := srv.enrichEpisode(jellyfin.Episode{
		ID:       "item02",
		Name:     "02",
		HostPath: epNoCover,
		ImageURL: fallbackJF,
	})
	if dto2.ImageURL != fallbackJF {
		t.Fatalf("expected jellyfin fallback %q, got %q", fallbackJF, dto2.ImageURL)
	}
}
