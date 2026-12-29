package events

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	MaxClipBytes    = 5 * 1024 * 1024 // 5 MiB per short child utterance
	maxMemoryEvents = 2000
	defaultLimit    = 50
	maxLimit        = 500
)

// Event represents a structured InteractionEvent persisted to events.jsonl.
type Event struct {
	Seq          int64                  `json:"seq"`
	Ts           time.Time              `json:"ts"`
	RoomCode     string                 `json:"room_code"`
	LessonID     string                 `json:"lesson_id,omitempty"`
	ActivityID   string                 `json:"activity_id,omitempty"`
	SourceDevice string                 `json:"source_device"`
	Type         string                 `json:"type"`
	Milestone    bool                   `json:"milestone,omitempty"`
	Payload      map[string]interface{} `json:"payload,omitempty"`
}

// SummaryStats aggregates recent interaction quality metrics for AI tutors.
type SummaryStats struct {
	TotalEvents       int     `json:"total_events"`
	LatestSeq         int64   `json:"latest_seq"`
	CardTapCount      int     `json:"card_tap_count"`
	CardCorrectCount  int     `json:"card_correct_count"`
	CardAccuracy      float64 `json:"card_accuracy"`
	AvgLatencyMs      float64 `json:"avg_latency_ms"`
	SpeechCount       int     `json:"speech_count"`
	BookHotspotCount  int     `json:"book_hotspot_count"`
	LessonStarts      int     `json:"lesson_starts"`
	LessonCompletions int     `json:"lesson_completions"`
}

// IsMilestone reports whether an event type is a milestone boundary suitable for low-token AI wakeups.
func IsMilestone(eventType string) bool {
	switch eventType {
	case "lesson.started", "video.cut_reached", "lesson.completed", "control.mode_changed":
		return true
	default:
		return false
	}
}

type subscriber struct {
	roomCode       string
	milestonesOnly bool
	ch             chan Event
}

// Store manages append-only InteractionEvent persistence, live SSE fanout, and local speech clip retention.
type Store struct {
	mu          sync.RWMutex
	logPath     string
	clipsDir    string
	nextSeq     int64
	events      []Event
	subscribers map[*subscriber]struct{}
}

// Open initializes events.jsonl and clips/ inside dataDir, recovering the monotonic seq counter.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	clipsDir := filepath.Join(dataDir, "clips")
	if err := os.MkdirAll(clipsDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		logPath:     filepath.Join(dataDir, "events.jsonl"),
		clipsDir:    clipsDir,
		nextSeq:     1,
		events:      make([]Event, 0, 128),
		subscribers: make(map[*subscriber]struct{}),
	}
	if err := s.loadExisting(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadExisting() error {
	f, err := os.Open(s.logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		if ev.Seq >= s.nextSeq {
			s.nextSeq = ev.Seq + 1
		}
		s.events = append(s.events, ev)
		if len(s.events) > maxMemoryEvents {
			s.events = append([]Event(nil), s.events[len(s.events)-maxMemoryEvents:]...)
		}
	}
	return scanner.Err()
}

// Append assigns a monotonic seq, persists to events.jsonl, and notifies matching subscribers.
func (s *Store) Append(ev Event) (Event, error) {
	if strings.TrimSpace(ev.Type) == "" {
		return Event{}, errors.New("event type is required")
	}
	if ev.Ts.IsZero() {
		ev.Ts = time.Now().UTC()
	}
	if ev.SourceDevice == "" {
		ev.SourceDevice = "engine"
	}
	ev.Milestone = ev.Milestone || IsMilestone(ev.Type)

	s.mu.Lock()
	ev.Seq = s.nextSeq
	s.nextSeq++

	line, err := json.Marshal(ev)
	if err != nil {
		s.mu.Unlock()
		return Event{}, err
	}
	f, err := os.OpenFile(s.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		s.mu.Unlock()
		return Event{}, err
	}
	_, werr := f.Write(append(line, '\n'))
	cerr := f.Close()
	if werr != nil {
		s.mu.Unlock()
		return Event{}, werr
	}
	if cerr != nil {
		s.mu.Unlock()
		return Event{}, cerr
	}

	s.events = append(s.events, ev)
	if len(s.events) > maxMemoryEvents {
		s.events = append([]Event(nil), s.events[len(s.events)-maxMemoryEvents:]...)
	}

	subs := make([]*subscriber, 0, len(s.subscribers))
	for sub := range s.subscribers {
		if sub.roomCode != "" && sub.roomCode != ev.RoomCode {
			continue
		}
		if sub.milestonesOnly && !ev.Milestone {
			continue
		}
		subs = append(subs, sub)
	}
	s.mu.Unlock()

	for _, sub := range subs {
		select {
		case sub.ch <- ev:
		default:
		}
	}
	return ev, nil
}

// List returns events matching roomCode (if non-empty) with seq > sinceSeq.
func (s *Store) List(roomCode string, sinceSeq int64, limit int, milestonesOnly bool) []Event {
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Event, 0, limit)
	for _, ev := range s.events {
		if ev.Seq <= sinceSeq {
			continue
		}
		if roomCode != "" && ev.RoomCode != roomCode {
			continue
		}
		if milestonesOnly && !ev.Milestone {
			continue
		}
		out = append(out, ev)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// LatestSeq returns the highest persisted event seq (0 if empty).
func (s *Store) LatestSeq() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.nextSeq <= 1 {
		return 0
	}
	return s.nextSeq - 1
}

// Subscribe creates a live stream channel for matching events. Call cancel() when done.
func (s *Store) Subscribe(roomCode string, milestonesOnly bool) (<-chan Event, func()) {
	sub := &subscriber{
		roomCode:       roomCode,
		milestonesOnly: milestonesOnly,
		ch:             make(chan Event, 32),
	}
	s.mu.Lock()
	s.subscribers[sub] = struct{}{}
	s.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subscribers, sub)
			s.mu.Unlock()
		})
	}
	return sub.ch, cancel
}

// SaveClip writes a short local audio recording under clips/ and returns its safe clip ID.
func (s *Store) SaveClip(roomCode, ext string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", errors.New("empty audio clip")
	}
	if len(data) > MaxClipBytes {
		return "", fmt.Errorf("audio clip exceeds max size (%d bytes)", MaxClipBytes)
	}
	cleanExt := normalizeClipExt(ext)
	randBytes := make([]byte, 4)
	_, _ = rand.Read(randBytes)
	safeRoom := sanitizeToken(roomCode)
	if safeRoom == "" {
		safeRoom = "room"
	}
	clipID := fmt.Sprintf("clip_%s_%d_%s%s", safeRoom, time.Now().UTC().UnixMilli(), hex.EncodeToString(randBytes), cleanExt)
	dst := filepath.Join(s.clipsDir, clipID)
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return "", err
	}
	return clipID, nil
}

// ClipPath resolves a validated clip ID to its local file path inside clipsDir, rejecting traversal.
func (s *Store) ClipPath(clipID string) (string, error) {
	if err := ValidateClipID(clipID); err != nil {
		return "", err
	}
	full := filepath.Join(s.clipsDir, clipID)
	absBase, err := filepath.Abs(s.clipsDir)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(absTarget, absBase+string(filepath.Separator)) {
		return "", errors.New("forbidden clip path")
	}
	info, err := os.Stat(absTarget)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("clip is a directory")
	}
	return absTarget, nil
}

// ValidateClipID enforces strict single-segment filenames without separators or traversal.
func ValidateClipID(clipID string) error {
	if clipID == "" || len(clipID) > 128 {
		return errors.New("invalid clip id")
	}
	if strings.Contains(clipID, "/") || strings.Contains(clipID, "\\") || strings.Contains(clipID, "..") {
		return errors.New("path traversal rejected")
	}
	for i := 0; i < len(clipID); i++ {
		c := clipID[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.'
		if !ok {
			return fmt.Errorf("invalid character in clip id: %q", clipID)
		}
	}
	return nil
}

// CleanupExpiredClips removes local audio clips older than ttl relative to now.
func (s *Store) CleanupExpiredClips(ttl time.Duration, now time.Time) (int, error) {
	if ttl <= 0 {
		return 0, nil
	}
	entries, err := os.ReadDir(s.clipsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	cutoff := now.Add(-ttl)
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(filepath.Join(s.clipsDir, entry.Name())); err == nil {
				removed++
			}
		}
	}
	return removed, nil
}

// StartClipCleaner runs periodic TTL cleanup for recorded speech clips until ctx is canceled.
func (s *Store) StartClipCleaner(ctx context.Context, ttl, interval time.Duration) {
	if ttl <= 0 {
		return
	}
	if interval <= 0 {
		interval = time.Hour
	}
	_, _ = s.CleanupExpiredClips(ttl, time.Now().UTC())
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				_, _ = s.CleanupExpiredClips(ttl, now.UTC())
			}
		}
	}()
}

// Summary computes aggregated interaction metrics across buffered events (optionally filtered by roomCode).
func (s *Store) Summary(roomCode string) SummaryStats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var stats SummaryStats
	if s.nextSeq > 1 {
		stats.LatestSeq = s.nextSeq - 1
	}
	var latencySum float64
	var latencyCount int

	for _, ev := range s.events {
		if roomCode != "" && ev.RoomCode != roomCode {
			continue
		}
		stats.TotalEvents++
		switch ev.Type {
		case "card.tapped":
			stats.CardTapCount++
			if ok, _ := ev.Payload["correct"].(bool); ok {
				stats.CardCorrectCount++
			}
			if ms, ok := asFloat(ev.Payload["latency_ms"]); ok && ms > 0 {
				latencySum += ms
				latencyCount++
			}
		case "speech.recorded":
			stats.SpeechCount++
		case "book.hotspot_tapped":
			stats.BookHotspotCount++
		case "lesson.started":
			stats.LessonStarts++
		case "lesson.completed":
			stats.LessonCompletions++
		}
	}
	if stats.CardTapCount > 0 {
		stats.CardAccuracy = float64(stats.CardCorrectCount) / float64(stats.CardTapCount)
	}
	if latencyCount > 0 {
		stats.AvgLatencyMs = latencySum / float64(latencyCount)
	}
	return stats
}

func normalizeClipExt(ext string) string {
	e := strings.ToLower(strings.TrimSpace(ext))
	if e != "" && !strings.HasPrefix(e, ".") {
		e = "." + e
	}
	switch e {
	case ".webm", ".wav", ".ogg", ".mp3", ".m4a", ".pcm":
		return e
	default:
		return ".webm"
	}
}

func sanitizeToken(raw string) string {
	var b strings.Builder
	for i := 0; i < len(raw) && b.Len() < 16; i++ {
		c := raw[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func asFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
