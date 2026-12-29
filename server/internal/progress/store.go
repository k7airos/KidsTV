package progress

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// LessonRecord stores completion state for one lesson.
type LessonRecord struct {
	LessonKey   string    `json:"lesson_key"`
	Title       string    `json:"title,omitempty"`
	Stars       int       `json:"stars"`
	StickerID   string    `json:"sticker_id,omitempty"`
	PlayCount   int       `json:"play_count"`
	CompletedAt time.Time `json:"completed_at"`
}

// Snapshot represents all local learning progress.
type Snapshot struct {
	TotalStars int                     `json:"total_stars"`
	Stickers   []string                `json:"stickers"`
	Lessons    map[string]LessonRecord `json:"lessons"`
	UpdatedAt  time.Time               `json:"updated_at"`
}

// Store persists learning progress as an atomic JSON file with zero CGO dependencies.
type Store struct {
	mu   sync.RWMutex
	path string
	data Snapshot
}

// Open loads or initializes the progress store in dataDir.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		path: filepath.Join(dataDir, "progress.json"),
		data: Snapshot{
			Stickers: []string{},
			Lessons:  map[string]LessonRecord{},
		},
	}
	raw, err := os.ReadFile(s.path)
	if err == nil && len(raw) > 0 {
		var loaded Snapshot
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.Lessons == nil {
				loaded.Lessons = map[string]LessonRecord{}
			}
			if loaded.Stickers == nil {
				loaded.Stickers = []string{}
			}
			s.data = loaded
		}
	}
	return s, nil
}

// Dir returns the directory containing progress.json.
func (s *Store) Dir() string {
	return filepath.Dir(s.path)
}

// Snapshot returns a deep copy of current progress.
func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := Snapshot{
		TotalStars: s.data.TotalStars,
		Stickers:   append([]string{}, s.data.Stickers...),
		Lessons:    make(map[string]LessonRecord, len(s.data.Lessons)),
		UpdatedAt:  s.data.UpdatedAt,
	}
	for k, v := range s.data.Lessons {
		out.Lessons[k] = v
	}
	return out
}

// GetLesson returns the progress record for a single lesson key.
func (s *Store) GetLesson(key string) (LessonRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.data.Lessons[key]
	return rec, ok
}

// RecordCompletion saves lesson completion, updates stars & stickers, and flushes to disk.
func (s *Store) RecordCompletion(lessonKey, title string, stars int, stickerID string) (Snapshot, error) {
	if stars <= 0 {
		stars = 3
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := s.data.Lessons[lessonKey]
	rec.LessonKey = lessonKey
	if title != "" {
		rec.Title = title
	}
	if stars > rec.Stars {
		rec.Stars = stars
	}
	if stickerID != "" {
		rec.StickerID = stickerID
		if !contains(s.data.Stickers, stickerID) {
			s.data.Stickers = append(s.data.Stickers, stickerID)
		}
	}
	rec.PlayCount++
	rec.CompletedAt = time.Now().UTC()
	s.data.Lessons[lessonKey] = rec

	total := 0
	for _, r := range s.data.Lessons {
		total += r.Stars
	}
	s.data.TotalStars = total
	s.data.UpdatedAt = rec.CompletedAt

	if err := s.saveLocked(); err != nil {
		return Snapshot{}, err
	}

	out := Snapshot{
		TotalStars: s.data.TotalStars,
		Stickers:   append([]string{}, s.data.Stickers...),
		Lessons:    make(map[string]LessonRecord, len(s.data.Lessons)),
		UpdatedAt:  s.data.UpdatedAt,
	}
	for k, v := range s.data.Lessons {
		out.Lessons[k] = v
	}
	return out, nil
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func contains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
