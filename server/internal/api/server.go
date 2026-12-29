package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/k7airos/kidstv/server/internal/config"
	"github.com/k7airos/kidstv/server/internal/events"
	"github.com/k7airos/kidstv/server/internal/jellyfin"
	"github.com/k7airos/kidstv/server/internal/manifest"
	"github.com/k7airos/kidstv/server/internal/progress"
	"github.com/k7airos/kidstv/server/internal/room"
	"github.com/k7airos/kidstv/server/internal/web"
)

const Version = "0.2.0"

// Server exposes the KidsTV Companion Engine HTTP & WebSocket API.
type Server struct {
	cfg      config.Config
	jf       *jellyfin.Client
	store    *progress.Store
	events   *events.Store
	hub      *room.Hub
	mux      *http.ServeMux
	upgrader websocket.Upgrader
	bgCancel context.CancelFunc

	lessonMu   sync.RWMutex
	lessonDirs map[string]lessonEntry
}

type lessonEntry struct {
	Key            string
	Dir            string
	JellyfinItemID string
	VideoHostPath  string
}

type EpisodeDTO struct {
	ID             string  `json:"id"`
	LessonKey      string  `json:"lesson_key"`
	Name           string  `json:"name"`
	Title          string  `json:"title"`
	DurationSec    float64 `json:"duration_sec"`
	Played         bool    `json:"played"`
	StreamURL      string  `json:"stream_url"`
	ImageURL       string  `json:"image_url,omitempty"`
	HasLesson      bool    `json:"has_lesson"`
	VideoCutSec    float64 `json:"video_cut_sec"`
	ManifestURL    string  `json:"manifest_url,omitempty"`
	Stars          int     `json:"stars"`
	PlayCount      int     `json:"play_count"`
}

func NewServer(cfg config.Config, store *progress.Store) (*Server, error) {
	var jf *jellyfin.Client
	if cfg.HasJellyfin() {
		jf = jellyfin.NewClient(
			cfg.JellyfinURL,
			cfg.JellyfinUser,
			cfg.JellyfinPassword,
			cfg.JellyfinToken,
			cfg.JellyfinUserID,
			cfg.MediaRoot,
			cfg.JellyfinMediaPrefix,
		)
	}
	dataDir := cfg.DataDir
	if dataDir == "" && store != nil {
		dataDir = store.Dir()
	}
	evStore, err := events.Open(dataDir)
	if err != nil {
		return nil, fmt.Errorf("open events store: %w", err)
	}

	bgCtx, bgCancel := context.WithCancel(context.Background())
	hub := room.NewHub()
	if cfg.AgentLeaseSec > 0 {
		hub.SetDefaultLease(time.Duration(cfg.AgentLeaseSec) * time.Second)
	}

	s := &Server{
		cfg:        cfg,
		jf:         jf,
		store:      store,
		events:     evStore,
		hub:        hub,
		mux:        http.NewServeMux(),
		bgCancel:   bgCancel,
		lessonDirs: make(map[string]lessonEntry),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
	}

	s.hub.OnPeerEvent = s.handlePeerTelemetry
	s.hub.OnLeaseExpired = s.handleLeaseExpired
	s.hub.StartLeaseWatchdog(bgCtx, time.Second)

	clipTTLHours := cfg.ClipTTLHours
	if clipTTLHours <= 0 {
		clipTTLHours = 168
	}
	s.events.StartClipCleaner(bgCtx, time.Duration(clipTTLHours)*time.Hour, time.Hour)

	// Register built-in demo lesson if directory exists.
	if cfg.DemoDir != "" {
		if absDemo, err := filepath.Abs(cfg.DemoDir); err == nil {
			if _, err := os.Stat(filepath.Join(absDemo, "manifest.json")); err == nil {
				s.registerLesson(lessonEntry{
					Key: "demo-colors-01",
					Dir: absDemo,
				})
			}
		}
	}

	// Ensure default family room exists on startup.
	if cfg.DefaultRoom != "" {
		s.hub.EnsureRoom(cfg.DefaultRoom)
	}

	s.registerRoutes()
	return s, nil
}

// Close stops background watchdogs (lease expiry & clip TTL cleaner).
func (s *Server) Close() {
	if s.bgCancel != nil {
		s.bgCancel()
	}
}

// Hub exposes the room hub for advanced lifecycle/testing hooks.
func (s *Server) Hub() *room.Hub {
	return s.hub
}

// Events exposes the telemetry store for advanced inspection/testing hooks.
func (s *Server) Events() *events.Store {
	return s.events
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/healthz", s.handleHealth)
	s.mux.HandleFunc("/api/config", s.handlePublicConfig)
	s.mux.HandleFunc("/api/catalog", s.handleCatalog)
	s.mux.HandleFunc("/api/catalog/folders", s.handleFolders)
	s.mux.HandleFunc("/api/catalog/episodes", s.handleEpisodes)
	s.mux.HandleFunc("/api/lessons/", s.handleLessons)
	s.mux.HandleFunc("/api/progress", s.handleProgress)
	s.mux.HandleFunc("/api/progress/complete", s.handleProgressComplete)
	s.mux.HandleFunc("/api/rooms", s.handleRooms)
	s.mux.HandleFunc("/api/rooms/", s.handleRoomSubroutes)
	s.mux.HandleFunc("/ws/room/", s.handleRoomWS)

	// Fail-closed Agent Control Plane (/api/v1/agent/*)
	s.mux.HandleFunc("/api/v1/agent/rooms/", s.requireAgentAuth(s.handleAgentRooms))
	s.mux.HandleFunc("/api/v1/agent/progress/summary", s.requireAgentAuth(s.handleAgentProgressSummary))
	s.mux.HandleFunc("/api/v1/agent/clips/", s.requireAgentAuth(s.handleAgentClips))

	// Embedded frontends
	s.mux.HandleFunc("/", s.handleRoot)
	s.mux.HandleFunc("/tv", s.handleTVPage)
	s.mux.HandleFunc("/tv/", s.handleTVPage)
	s.mux.HandleFunc("/c/", s.handleCompanionPage)

	staticSub, err := fs.Sub(web.StaticFS, "static")
	if err == nil {
		s.mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	mode := "demo"
	if s.jf != nil {
		mode = "jellyfin"
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":            "ok",
		"version":           Version,
		"mode":              mode,
		"default_room":      s.cfg.DefaultRoom,
		"public_url":        s.cfg.PublicURL,
		"agent_api_enabled": strings.TrimSpace(s.cfg.AgentToken) != "",
	})
}

func (s *Server) handlePublicConfig(w http.ResponseWriter, r *http.Request) {
	mode := "demo"
	if s.jf != nil {
		mode = "jellyfin"
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"version":      Version,
		"mode":         mode,
		"default_room": s.cfg.DefaultRoom,
		"public_url":   s.resolvePublicURL(r),
	})
}

func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	if s.jf == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"mode": "demo",
			"libraries": []jellyfin.Library{
				{ID: "demo-lib", Name: "Demo Starter · Hello Colors", CollectionType: "demo"},
			},
		})
		return
	}
	libs, err := s.jf.GetLibraries(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "failed to load Jellyfin libraries: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"mode":      "jellyfin",
		"libraries": libs,
	})
}

func (s *Server) handleFolders(w http.ResponseWriter, r *http.Request) {
	parentID := strings.TrimSpace(r.URL.Query().Get("parent_id"))
	if s.jf == nil || parentID == "demo-lib" {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"folders": []jellyfin.Folder{
				{ID: "demo-w01", Name: "Week 01 · Demo"},
			},
		})
		return
	}
	if parentID == "" {
		writeError(w, http.StatusBadRequest, "parent_id is required")
		return
	}
	folders, err := s.jf.GetFolders(r.Context(), parentID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "failed to load folders: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"folders": folders,
	})
}

func (s *Server) handleEpisodes(w http.ResponseWriter, r *http.Request) {
	parentID := strings.TrimSpace(r.URL.Query().Get("parent_id"))
	if s.jf == nil || parentID == "demo-w01" {
		eps := s.demoEpisodes()
		writeJSON(w, http.StatusOK, map[string]interface{}{"episodes": eps})
		return
	}
	if parentID == "" {
		writeError(w, http.StatusBadRequest, "parent_id is required")
		return
	}
	rawEps, err := s.jf.GetEpisodes(r.Context(), parentID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "failed to load episodes: "+err.Error())
		return
	}
	dtos := make([]EpisodeDTO, 0, len(rawEps))
	for _, ep := range rawEps {
		dto := s.enrichEpisode(ep)
		dtos = append(dtos, dto)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"episodes": dtos})
}

func (s *Server) demoEpisodes() []EpisodeDTO {
	entry, ok := s.getLesson("demo-colors-01")
	if !ok {
		return []EpisodeDTO{}
	}
	m, err := manifest.LoadFile(filepath.Join(entry.Dir, "manifest.json"))
	if err != nil {
		return []EpisodeDTO{}
	}
	rec, _ := s.store.GetLesson(entry.Key)
	imageURL := "/api/lessons/" + entry.Key + "/assets/cards/red.svg"
	if coverRel := resolveSidecarCover(entry.Dir, m.Cover); coverRel != "" {
		imageURL = "/api/lessons/" + entry.Key + "/assets/" + coverRel
	}
	return []EpisodeDTO{{
		ID:          entry.Key,
		LessonKey:   entry.Key,
		Name:        "01",
		Title:       m.Title,
		DurationSec: m.Media.DurationSec,
		Played:      rec.PlayCount > 0,
		StreamURL:   "/api/lessons/" + entry.Key + "/assets/" + m.Media.RelativePath,
		ImageURL:    imageURL,
		HasLesson:   true,
		VideoCutSec: m.Media.VideoCutSec,
		ManifestURL: "/api/lessons/" + entry.Key + "/manifest",
		Stars:       rec.Stars,
		PlayCount:   rec.PlayCount,
	}}
}

func resolveSidecarCover(sidecarDir, manifestCover string) string {
	candidates := make([]string, 0, 2)
	if manifestCover != "" && manifest.ValidateAssetRelPath(manifestCover) == nil {
		candidates = append(candidates, manifestCover)
	}
	if manifestCover != "cover.webp" {
		candidates = append(candidates, "cover.webp")
	}
	for _, rel := range candidates {
		full := filepath.Join(sidecarDir, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err == nil && !info.IsDir() && info.Size() > 0 {
			return filepath.ToSlash(rel)
		}
	}
	return ""
}

func (s *Server) enrichEpisode(ep jellyfin.Episode) EpisodeDTO {
	lessonKey := "jf_" + ep.ID
	rec, _ := s.store.GetLesson(lessonKey)
	dto := EpisodeDTO{
		ID:          ep.ID,
		LessonKey:   lessonKey,
		Name:        ep.Name,
		Title:       ep.Name,
		DurationSec: ep.DurationSec,
		Played:      ep.Played || rec.PlayCount > 0,
		StreamURL:   ep.StreamURL,
		ImageURL:    ep.ImageURL,
		Stars:       rec.Stars,
		PlayCount:   rec.PlayCount,
	}
	if sidecarDir, ok := manifest.SidecarDirForVideo(ep.HostPath); ok {
		m, err := manifest.LoadFile(filepath.Join(sidecarDir, "manifest.json"))
		if err == nil {
			s.registerLesson(lessonEntry{
				Key:            lessonKey,
				Dir:            sidecarDir,
				JellyfinItemID: ep.ID,
				VideoHostPath:  ep.HostPath,
			})
			dto.HasLesson = true
			dto.VideoCutSec = m.Media.VideoCutSec
			dto.ManifestURL = "/api/lessons/" + lessonKey + "/manifest"
			if m.Title != "" {
				dto.Title = m.Title
			}
			if coverRel := resolveSidecarCover(sidecarDir, m.Cover); coverRel != "" {
				dto.ImageURL = "/api/lessons/" + lessonKey + "/assets/" + coverRel
			}
		} else {
			log.Printf("warn: invalid sidecar manifest for %s: %v", ep.HostPath, err)
		}
	}
	return dto
}

func (s *Server) handleLessons(w http.ResponseWriter, r *http.Request) {
	// Routes:
	// GET /api/lessons/{lessonKey}/manifest
	// GET /api/lessons/{lessonKey}/assets/{relPath...}
	rest := strings.TrimPrefix(r.URL.Path, "/api/lessons/")
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 2 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "invalid lesson route")
		return
	}
	key := parts[0]
	action := parts[1]

	entry, ok := s.resolveLesson(r.Context(), key)
	if !ok {
		writeError(w, http.StatusNotFound, "lesson not found: "+key)
		return
	}

	switch action {
	case "manifest":
		m, err := manifest.LoadFile(filepath.Join(entry.Dir, "manifest.json"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		assetBase := "/api/lessons/" + key + "/assets/"
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"lesson_key":       key,
			"jellyfin_item_id": entry.JellyfinItemID,
			"asset_base":       assetBase,
			"manifest":         m,
		})
	case "assets":
		if len(parts) < 3 || parts[2] == "" {
			writeError(w, http.StatusNotFound, "asset path required")
			return
		}
		relPath := parts[2]
		if err := manifest.ValidateAssetRelPath(relPath); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		fullPath := filepath.Join(entry.Dir, filepath.FromSlash(relPath))
		absBase, _ := filepath.Abs(entry.Dir)
		absTarget, _ := filepath.Abs(fullPath)
		if !strings.HasPrefix(absTarget, absBase+string(filepath.Separator)) {
			writeError(w, http.StatusForbidden, "forbidden asset path")
			return
		}
		if ext := strings.ToLower(filepath.Ext(absTarget)); ext != "" {
			if ct := mimeTypeForExt(ext); ct != "" {
				w.Header().Set("Content-Type", ct)
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, absTarget)
	default:
		writeError(w, http.StatusNotFound, "unknown lesson subroute")
	}
}

func (s *Server) resolveLesson(ctx context.Context, key string) (lessonEntry, bool) {
	if entry, ok := s.getLesson(key); ok {
		return entry, true
	}
	// On-demand Jellyfin lookup if server restarted and TV directly requests /api/lessons/jf_<id>/manifest
	if s.jf != nil && strings.HasPrefix(key, "jf_") {
		itemID := strings.TrimPrefix(key, "jf_")
		ep, err := s.jf.GetEpisodeByID(ctx, itemID)
		if err == nil && ep != nil {
			if sidecarDir, ok := manifest.SidecarDirForVideo(ep.HostPath); ok {
				entry := lessonEntry{
					Key:            key,
					Dir:            sidecarDir,
					JellyfinItemID: ep.ID,
					VideoHostPath:  ep.HostPath,
				}
				s.registerLesson(entry)
				return entry, true
			}
		}
	}
	// Optional base64-encoded relative directory key under mediaRoot
	if s.cfg.MediaRoot != "" && strings.HasPrefix(key, "rel_") {
		decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(key, "rel_"))
		if err == nil {
			rel := string(decoded)
			if manifest.ValidateAssetRelPath(rel) == nil {
				dir := filepath.Join(s.cfg.MediaRoot, filepath.FromSlash(rel))
				if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
					entry := lessonEntry{Key: key, Dir: dir}
					s.registerLesson(entry)
					return entry, true
				}
			}
		}
	}
	return lessonEntry{}, false
}

func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot())
}

func (s *Server) handleProgressComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req struct {
		LessonKey      string  `json:"lesson_key"`
		JellyfinItemID string  `json:"jellyfin_item_id"`
		RoomCode       string  `json:"room_code"`
		Title          string  `json:"title"`
		Stars          int     `json:"stars"`
		StickerID      string  `json:"sticker_id"`
		DurationSec    float64 `json:"duration_sec"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if req.LessonKey == "" {
		writeError(w, http.StatusBadRequest, "lesson_key is required")
		return
	}
	snap, err := s.store.RecordCompletion(req.LessonKey, req.Title, req.Stars, req.StickerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	roomCode := strings.TrimSpace(req.RoomCode)
	if roomCode == "" {
		roomCode = s.cfg.DefaultRoom
	}
	if s.events != nil {
		_, _ = s.events.Append(events.Event{
			RoomCode:     roomCode,
			LessonID:     req.LessonKey,
			SourceDevice: "tv",
			Type:         "lesson.completed",
			Payload: map[string]interface{}{
				"title":      req.Title,
				"stars":      req.Stars,
				"sticker_id": req.StickerID,
			},
		})
	}

	jfSynced := false
	jfItemID := req.JellyfinItemID
	if jfItemID == "" && strings.HasPrefix(req.LessonKey, "jf_") {
		jfItemID = strings.TrimPrefix(req.LessonKey, "jf_")
	}
	if s.jf != nil && jfItemID != "" {
		if err := s.jf.MarkPlayed(r.Context(), jfItemID, req.DurationSec); err != nil {
			log.Printf("warn: jellyfin mark played failed for %s: %v", jfItemID, err)
		} else {
			jfSynced = true
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":              true,
		"jellyfin_synced": jfSynced,
		"progress":        snap,
	})
}

func (s *Server) handleRooms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	preferred := req.Code
	if preferred == "" {
		preferred = s.cfg.DefaultRoom
	}
	info := s.hub.EnsureRoom(preferred)
	pub := s.resolvePublicURL(r)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"code":          info.Code,
		"tv_count":      info.TVCount,
		"companion_count": info.CompanionCount,
		"companion_url": pub + "/c/" + info.Code,
		"qr_svg_url":    "/api/rooms/" + info.Code + "/qr.svg",
		"ws_url":        "/ws/room/" + info.Code,
	})
}

func (s *Server) handleRoomSubroutes(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/rooms/")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "room code required")
		return
	}
	code := parts[0]
	if len(parts) == 1 {
		info, ok := s.hub.GetRoom(code)
		if !ok {
			info = s.hub.EnsureRoom(code)
		}
		pub := s.resolvePublicURL(r)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"code":            info.Code,
			"tv_count":        info.TVCount,
			"companion_count": info.CompanionCount,
			"state_version":   info.StateVersion,
			"control_mode":    info.ControlMode,
			"ai_lease_until":  info.AILeaseUntil,
			"injected_card":   info.InjectedCard,
			"state":           info.State,
			"companion_url":   pub + "/c/" + info.Code,
			"qr_svg_url":      "/api/rooms/" + info.Code + "/qr.svg",
		})
		return
	}
	if len(parts) == 2 && parts[1] == "speech" {
		s.handleRoomSpeechUpload(w, r, code)
		return
	}
	if len(parts) == 2 && parts[1] == "qr.svg" {
		target := s.resolvePublicURL(r) + "/c/" + code
		svg, err := room.RenderQRSVG(target)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "qr encode failed: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(svg)
		return
	}
	writeError(w, http.StatusNotFound, "unknown room route")
}

func (s *Server) handleRoomWS(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimPrefix(r.URL.Path, "/ws/room/")
	code = strings.Trim(code, "/")
	if code == "" {
		writeError(w, http.StatusBadRequest, "room code required")
		return
	}
	role := r.URL.Query().Get("role")
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade failed for room %s: %v", code, err)
		return
	}
	s.hub.ServePeer(code, role, conn)
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/tv", http.StatusFound)
}

func (s *Server) handleTVPage(w http.ResponseWriter, r *http.Request) {
	data, err := web.StaticFS.ReadFile("static/tv.html")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "missing tv.html")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func (s *Server) handleCompanionPage(w http.ResponseWriter, r *http.Request) {
	data, err := web.StaticFS.ReadFile("static/companion.html")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "missing companion.html")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func (s *Server) resolvePublicURL(r *http.Request) string {
	if s.cfg.PublicURL != "" && !strings.Contains(s.cfg.PublicURL, "127.0.0.1") {
		return s.cfg.PublicURL
	}
	if r != nil && r.Host != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		return scheme + "://" + r.Host
	}
	return s.cfg.PublicURL
}

func (s *Server) registerLesson(entry lessonEntry) {
	s.lessonMu.Lock()
	s.lessonDirs[entry.Key] = entry
	s.lessonMu.Unlock()
}

func (s *Server) getLesson(key string) (lessonEntry, bool) {
	s.lessonMu.RLock()
	entry, ok := s.lessonDirs[key]
	s.lessonMu.RUnlock()
	return entry, ok
}

func mimeTypeForExt(ext string) string {
	switch ext {
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".mp3":
		return "audio/mpeg"
	case ".mp4":
		return "video/mp4"
	case ".json":
		return "application/json"
	default:
		return mime.TypeByExtension(ext)
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]interface{}{
		"error":   http.StatusText(status),
		"message": message,
	})
}

// LogStartup prints a sanitized startup summary without exposing secrets.
func (s *Server) LogStartup() {
	mode := "demo"
	if s.jf != nil {
		mode = "jellyfin"
	}
	agentMode := "disabled"
	if strings.TrimSpace(s.cfg.AgentToken) != "" {
		agentMode = "enabled"
	}
	log.Printf("KidsTV Companion Engine v%s listening on %s (mode=%s, public_url=%s, default_room=%s, agent_api=%s)",
		Version, s.cfg.Addr, mode, s.cfg.PublicURL, s.cfg.DefaultRoom, agentMode)
	fmt.Printf("TV Stage:       %s/tv\nCompanion URL:  %s/c/%s\n", s.cfg.PublicURL, s.cfg.PublicURL, s.cfg.DefaultRoom)
}
