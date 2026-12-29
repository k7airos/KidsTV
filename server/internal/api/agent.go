package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/k7airos/kidstv/server/internal/events"
	"github.com/k7airos/kidstv/server/internal/room"
)

// requireAgentAuth enforces fail-closed Bearer token auth using constant-time comparison.
// If KIDSTV_AGENT_TOKEN is unset, all /api/v1/agent/* routes refuse access (503).
func (s *Server) requireAgentAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected := strings.TrimSpace(s.cfg.AgentToken)
		if expected == "" {
			writeError(w, http.StatusServiceUnavailable, "agent control plane disabled: KIDSTV_AGENT_TOKEN is not configured")
			return
		}
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		const prefix = "Bearer "
		if !strings.HasPrefix(auth, prefix) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="kidstv-agent"`)
			writeError(w, http.StatusUnauthorized, "missing Authorization Bearer token")
			return
		}
		got := strings.TrimSpace(auth[len(prefix):])
		if len(got) != len(expected) || subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="kidstv-agent"`)
			writeError(w, http.StatusUnauthorized, "invalid agent token")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleAgentRooms(w http.ResponseWriter, r *http.Request) {
	// Routes under /api/v1/agent/rooms/{code}/...
	//   GET  /api/v1/agent/rooms/{code}/state
	//   GET  /api/v1/agent/rooms/{code}/events
	//   GET  /api/v1/agent/rooms/{code}/events/stream
	//   POST /api/v1/agent/rooms/{code}/commands
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/agent/rooms/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "invalid agent room route")
		return
	}
	code := parts[0]
	action := parts[1]

	switch {
	case action == "state" && len(parts) == 2:
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		info, ok := s.hub.GetRoom(code)
		if !ok {
			info = s.hub.EnsureRoom(code)
		}
		writeJSON(w, http.StatusOK, info)

	case action == "events" && len(parts) == 2:
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		since, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("since")), 10, 64)
		limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
		milestonesOnly := parseBoolQuery(r.URL.Query().Get("milestones_only"))
		evs := s.events.List(code, since, limit, milestonesOnly)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"room_code":       code,
			"since":           since,
			"milestones_only": milestonesOnly,
			"latest_seq":      s.events.LatestSeq(),
			"events":          evs,
		})

	case action == "events" && len(parts) == 3 && parts[2] == "stream":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		s.handleAgentEventsStream(w, r, code)

	case action == "commands" && len(parts) == 2:
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		s.handleAgentCommand(w, r, code)

	default:
		writeError(w, http.StatusNotFound, "unknown agent room route")
	}
}

func (s *Server) handleAgentEventsStream(w http.ResponseWriter, r *http.Request, code string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	since, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("since")), 10, 64)
	milestonesOnly := parseBoolQuery(r.URL.Query().Get("milestones_only"))

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, cancel := s.events.Subscribe(code, milestonesOnly)
	defer cancel()

	writeEvent := func(ev events.Event) error {
		b, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Type, b)
		if err == nil {
			flusher.Flush()
		}
		return err
	}

	// Replay missed events strictly after `since` if requested.
	var lastSent int64 = since
	if since > 0 {
		for _, ev := range s.events.List(code, since, 200, milestonesOnly) {
			if err := writeEvent(ev); err != nil {
				return
			}
			lastSent = ev.Seq
		}
	} else {
		_, _ = fmt.Fprintf(w, ": connected room=%s milestones_only=%v\n\n", code, milestonesOnly)
		flusher.Flush()
	}

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			if ev.Seq <= lastSent {
				continue
			}
			if err := writeEvent(ev); err != nil {
				return
			}
			lastSent = ev.Seq
		case <-keepalive.C:
			if _, err := fmt.Fprintf(w, ": keepalive %d\n\n", time.Now().Unix()); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleAgentCommand(w http.ResponseWriter, r *http.Request, code string) {
	var req struct {
		Command         string                 `json:"command"`
		ExpectedVersion int64                  `json:"expected_version"`
		Payload         map[string]interface{} `json:"payload"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	cmd := strings.TrimSpace(req.Command)
	if req.Payload == nil {
		req.Payload = map[string]interface{}{}
	}

	switch cmd {
	case "release_control":
		info, err := s.hub.ReleaseControl(code, req.ExpectedVersion)
		if err != nil {
			s.writeCommandError(w, err)
			return
		}
		_, _ = s.events.Append(events.Event{
			RoomCode:     info.Code,
			SourceDevice: "agent",
			Type:         "control.mode_changed",
			Payload: map[string]interface{}{
				"control_mode":  info.ControlMode,
				"state_version": info.StateVersion,
				"reason":        "release_control",
			},
		})
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":      true,
			"command": cmd,
			"room":    info,
		})

	case "heartbeat":
		info, err := s.hub.AcquireOrRenewAI(code, req.ExpectedVersion, nil, false)
		if err != nil {
			s.writeCommandError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":      true,
			"command": cmd,
			"room":    info,
		})

	case "inject_card":
		card, err := parseInjectedCard(req.Payload)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		info, err := s.hub.AcquireOrRenewAI(code, req.ExpectedVersion, card, true)
		if err != nil {
			s.writeCommandError(w, err)
			return
		}
		rawCmd, _ := json.Marshal(map[string]interface{}{
			"command":       "inject_card",
			"state_version": info.StateVersion,
			"card":          card,
		})
		s.hub.BroadcastAgentCommand(info.Code, room.Envelope{
			Type:    "agent.command",
			Sender:  "agent",
			Payload: rawCmd,
		})
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":      true,
			"command": cmd,
			"card":    card,
			"room":    info,
		})

	case "speak_hint":
		text := strings.TrimSpace(stringField(req.Payload, "text"))
		if text == "" {
			writeError(w, http.StatusBadRequest, "speak_hint requires non-empty payload.text")
			return
		}
		audioURL := sanitizeLocalAudioURL(stringField(req.Payload, "audio_url"))
		tone := strings.TrimSpace(stringField(req.Payload, "tone"))
		if tone != "encourage" && tone != "guide" && tone != "praise" {
			tone = "encourage"
		}
		durationMs := intField(req.Payload, "duration_ms", 4500)
		if durationMs < 1500 {
			durationMs = 1500
		}
		if durationMs > 12000 {
			durationMs = 12000
		}
		info, err := s.hub.AcquireOrRenewAI(code, req.ExpectedVersion, nil, false)
		if err != nil {
			s.writeCommandError(w, err)
			return
		}
		rawCmd, _ := json.Marshal(map[string]interface{}{
			"command":       "speak_hint",
			"state_version": info.StateVersion,
			"text":          text,
			"tone":          tone,
			"duration_ms":   durationMs,
			"audio_url":     audioURL,
		})
		s.hub.BroadcastAgentCommand(info.Code, room.Envelope{
			Type:    "agent.command",
			Sender:  "agent",
			Payload: rawCmd,
		})
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":      true,
			"command": cmd,
			"room":    info,
		})

	case "start_lesson", "set_stage":
		info, err := s.hub.AcquireOrRenewAI(code, req.ExpectedVersion, nil, false)
		if err != nil {
			s.writeCommandError(w, err)
			return
		}
		cmdBody := map[string]interface{}{
			"command":       cmd,
			"state_version": info.StateVersion,
		}
		for k, v := range req.Payload {
			cmdBody[k] = v
		}
		rawCmd, _ := json.Marshal(cmdBody)
		s.hub.BroadcastAgentCommand(info.Code, room.Envelope{
			Type:    "agent.command",
			Sender:  "agent",
			Payload: rawCmd,
		})
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":      true,
			"command": cmd,
			"room":    info,
		})

	default:
		writeError(w, http.StatusBadRequest, "unsupported command: "+cmd)
	}
}

func (s *Server) writeCommandError(w http.ResponseWriter, err error) {
	if vce, ok := room.IsVersionConflict(err); ok {
		writeJSON(w, http.StatusConflict, map[string]interface{}{
			"error":           "Conflict",
			"message":         vce.Error(),
			"expected":        vce.Expected,
			"current_version": vce.Current,
			"room":            vce.Room,
		})
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func (s *Server) handleAgentProgressSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	roomCode := strings.TrimSpace(r.URL.Query().Get("room_code"))
	prog := s.store.Snapshot()
	stats := s.events.Summary(roomCode)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"room_code":         roomCode,
		"total_stars":       prog.TotalStars,
		"stickers":          prog.Stickers,
		"completed_lessons": len(prog.Lessons),
		"lessons":           prog.Lessons,
		"progress_updated":  prog.UpdatedAt,
		"interaction_stats": stats,
	})
}

func (s *Server) handleAgentClips(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	clipID := strings.TrimPrefix(r.URL.Path, "/api/v1/agent/clips/")
	if clipID == "" {
		writeError(w, http.StatusNotFound, "clip id required")
		return
	}
	if err := events.ValidateClipID(clipID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	fullPath, err := s.events.ClipPath(clipID)
	if err != nil {
		writeError(w, http.StatusNotFound, "clip not found")
		return
	}
	if ext := strings.ToLower(filepath.Ext(fullPath)); ext != "" {
		if ct := clipMimeType(ext); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, fullPath)
}

// handleRoomSpeechUpload accepts short child speech clips locally from /c/{code} or /tv
// (zero-barrier LAN input) and stores them under KIDSTV_DATA_DIR/clips/ with 7-day TTL.
// Downloading clips requires Bearer auth via /api/v1/agent/clips/{clipId}.
func (s *Server) handleRoomSpeechUpload(w http.ResponseWriter, r *http.Request, code string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var (
		audioBytes   []byte
		ext          string
		lessonID     string
		activityID   string
		sourceDevice = "companion"
		durationMs   int
		rmsPeak      float64
		transcript   string
	)

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(events.MaxClipBytes + 64*1024); err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
			return
		}
		file, hdr, err := r.FormFile("audio")
		if err != nil {
			writeError(w, http.StatusBadRequest, "missing multipart field 'audio'")
			return
		}
		defer file.Close()
		audioBytes, err = io.ReadAll(io.LimitReader(file, events.MaxClipBytes+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, "read audio failed: "+err.Error())
			return
		}
		if hdr != nil {
			ext = filepath.Ext(hdr.Filename)
		}
		lessonID = r.FormValue("lesson_id")
		activityID = r.FormValue("activity_id")
		if sd := strings.TrimSpace(r.FormValue("source_device")); sd != "" {
			sourceDevice = sd
		}
		durationMs, _ = strconv.Atoi(r.FormValue("duration_ms"))
		rmsPeak, _ = strconv.ParseFloat(r.FormValue("rms_peak"), 64)
		transcript = r.FormValue("transcript")
	} else {
		var body struct {
			AudioBase64  string  `json:"audio_base64"`
			Ext          string  `json:"ext"`
			LessonID     string  `json:"lesson_id"`
			ActivityID   string  `json:"activity_id"`
			SourceDevice string  `json:"source_device"`
			DurationMs   int     `json:"duration_ms"`
			RMSPeak      float64 `json:"rms_peak"`
			Transcript   string  `json:"transcript"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, events.MaxClipBytes*2)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
			return
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(body.AudioBase64))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid audio_base64: "+err.Error())
			return
		}
		audioBytes = decoded
		ext = body.Ext
		lessonID = body.LessonID
		activityID = body.ActivityID
		if strings.TrimSpace(body.SourceDevice) != "" {
			sourceDevice = strings.TrimSpace(body.SourceDevice)
		}
		durationMs = body.DurationMs
		rmsPeak = body.RMSPeak
		transcript = body.Transcript
	}

	clipID, err := s.events.SaveClip(code, ext, audioBytes)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	clipURL := "/api/v1/agent/clips/" + clipID
	ev, err := s.events.Append(events.Event{
		RoomCode:     code,
		LessonID:     lessonID,
		ActivityID:   activityID,
		SourceDevice: sourceDevice,
		Type:         "speech.recorded",
		Payload: map[string]interface{}{
			"clip_id":        clipID,
			"audio_clip_url": clipURL,
			"duration_ms":    durationMs,
			"rms_peak":       rmsPeak,
			"transcript":     transcript,
			"bytes":          len(audioBytes),
		},
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":             true,
		"clip_id":        clipID,
		"audio_clip_url": clipURL,
		"event":          ev,
	})
}

// handlePeerTelemetry maps selected WS envelopes into structured InteractionEvents
// without requiring extra HTTP calls from TV or Companion.
func (s *Server) handlePeerTelemetry(roomCode, role string, env room.Envelope) {
	if s.events == nil {
		return
	}
	var p map[string]interface{}
	if len(env.Payload) > 0 {
		_ = json.Unmarshal(env.Payload, &p)
	}
	if p == nil {
		p = map[string]interface{}{}
	}
	lessonID := stringField(p, "lesson_id")
	if lessonID == "" {
		lessonID = stringField(p, "lesson_key")
	}
	actID := stringField(p, "activity_id")
	srcDev := stringField(p, "source_device")
	if srcDev == "" {
		srcDev = role
	}

	var evType string
	payload := map[string]interface{}{}

	switch env.Type {
	case "lesson.started":
		evType = "lesson.started"
		copyFields(p, payload, "title", "has_lesson", "video_cut_sec")
	case "video.cut_reached":
		evType = "video.cut_reached"
		copyFields(p, payload, "video_cut_sec")
	case "telemetry.card_tapped":
		evType = "card.tapped"
		copyFields(p, payload, "chosen_id", "expected_id", "correct", "latency_ms", "injected", "card_id")
	case "activity.speak_detected":
		evType = "speech.recorded"
		copyFields(p, payload, "duration_ms", "rms_peak", "level", "audio_clip_url", "clip_id", "transcript", "source")
		if _, hasRMS := payload["rms_peak"]; !hasRMS {
			if lvl, ok := payload["level"]; ok {
				payload["rms_peak"] = lvl
			}
		}
	case "book.tap_hotspot":
		evType = "book.hotspot_tapped"
		copyFields(p, payload, "word", "page_index", "latency_ms")
	default:
		return
	}

	if _, err := s.events.Append(events.Event{
		RoomCode:     roomCode,
		LessonID:     lessonID,
		ActivityID:   actID,
		SourceDevice: srcDev,
		Type:         evType,
		Payload:      payload,
	}); err != nil {
		log.Printf("warn: append telemetry event %s failed: %v", evType, err)
	}
}

func (s *Server) handleLeaseExpired(info room.RoomInfo) {
	if s.events == nil {
		return
	}
	_, _ = s.events.Append(events.Event{
		RoomCode:     info.Code,
		SourceDevice: "engine",
		Type:         "control.mode_changed",
		Payload: map[string]interface{}{
			"control_mode":  info.ControlMode,
			"state_version": info.StateVersion,
			"reason":        "lease_expired",
		},
	})
}

func parseInjectedCard(p map[string]interface{}) (*room.InjectedCard, error) {
	prompt := strings.TrimSpace(stringField(p, "prompt"))
	title := strings.TrimSpace(stringField(p, "title"))
	if prompt == "" && title == "" {
		return nil, fmt.Errorf("inject_card requires payload.prompt or payload.title")
	}
	if prompt == "" {
		prompt = title
	}
	cardID := strings.TrimSpace(stringField(p, "card_id"))
	if cardID == "" {
		rb := make([]byte, 4)
		_, _ = rand.Read(rb)
		cardID = fmt.Sprintf("card_%d_%s", time.Now().UnixMilli(), hex.EncodeToString(rb))
	}
	allowDismiss := true
	if v, ok := p["allow_dismiss"].(bool); ok {
		allowDismiss = v
	}

	var options []room.InjectedOption
	if rawOpts, ok := p["options"].([]interface{}); ok {
		for idx, item := range rawOpts {
			if idx >= 4 {
				break
			}
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			oid := strings.TrimSpace(stringField(m, "id"))
			lbl := strings.TrimSpace(stringField(m, "label"))
			if oid == "" {
				oid = fmt.Sprintf("opt_%d", idx+1)
			}
			if lbl == "" {
				lbl = oid
			}
			imgURL := sanitizeLocalAssetURL(stringField(m, "image"))
			options = append(options, room.InjectedOption{
				ID:    oid,
				Label: lbl,
				Emoji: strings.TrimSpace(stringField(m, "emoji")),
				Image: imgURL,
			})
		}
	}

	return &room.InjectedCard{
		CardID:       cardID,
		Title:        title,
		Prompt:       prompt,
		Word:         strings.TrimSpace(stringField(p, "word")),
		Zh:           strings.TrimSpace(stringField(p, "zh")),
		Options:      options,
		AnswerID:     strings.TrimSpace(stringField(p, "answer_id")),
		AudioURL:     sanitizeLocalAudioURL(stringField(p, "audio_url")),
		AllowDismiss: allowDismiss,
		CreatedAt:    time.Now().UTC(),
	}, nil
}

func sanitizeLocalAudioURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	if strings.HasPrefix(u, "/api/") || strings.HasPrefix(u, "/static/") {
		if !strings.Contains(u, "..") {
			return u
		}
	}
	return ""
}

func sanitizeLocalAssetURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	if strings.HasPrefix(u, "/api/") || strings.HasPrefix(u, "/static/") {
		if !strings.Contains(u, "..") {
			return u
		}
	}
	return ""
}

func parseBoolQuery(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	return s == "1" || s == "true" || s == "yes"
}

func stringField(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func intField(m map[string]interface{}, key string, fallback int) int {
	if m == nil {
		return fallback
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return fallback
	}
}

func copyFields(src, dst map[string]interface{}, keys ...string) {
	for _, k := range keys {
		if v, ok := src[k]; ok {
			dst[k] = v
		}
	}
}

func clipMimeType(ext string) string {
	switch ext {
	case ".webm":
		return "audio/webm"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/mp4"
	case ".pcm":
		return "application/octet-stream"
	default:
		return "application/octet-stream"
	}
}
