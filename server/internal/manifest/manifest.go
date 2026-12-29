package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const CurrentSchemaVersion = 1

// Manifest represents a KidsTV lesson sidecar manifest.json (v1).
type Manifest struct {
	SchemaVersion int          `json:"schema_version"`
	LessonID      string       `json:"lesson_id"`
	Title         string       `json:"title"`
	Cover         string       `json:"cover,omitempty"`
	Level         string       `json:"level,omitempty"`
	AgeRange      string       `json:"age_range,omitempty"`
	Media         MediaInfo    `json:"media"`
	Vocabulary    []VocabItem  `json:"vocabulary,omitempty"`
	Activities    []Activity   `json:"activities"`
	Reward        RewardConfig `json:"reward"`
}

type MediaInfo struct {
	RelativePath string  `json:"relative_path"`
	VideoCutSec  float64 `json:"video_cut_sec"`
	DurationSec  float64 `json:"duration_sec"`
}

type VocabItem struct {
	Word     string `json:"word"`
	Phonetic string `json:"phonetic,omitempty"`
	Zh       string `json:"zh,omitempty"`
}

type Activity struct {
	ID             string         `json:"id"`
	Type           string         `json:"type"`
	Word           string         `json:"word,omitempty"`
	Phonetic       string         `json:"phonetic,omitempty"`
	Zh             string         `json:"zh,omitempty"`
	PromptText     string         `json:"prompt_text,omitempty"`
	PromptAudio    string         `json:"prompt_audio,omitempty"`
	Image          string         `json:"image,omitempty"`
	AudioNormal    string         `json:"audio_normal,omitempty"`
	AudioSlow      string         `json:"audio_slow,omitempty"`
	AutoAdvanceSec int            `json:"auto_advance_sec,omitempty"`
	Options        []PickOption   `json:"options,omitempty"`
	AnswerID       string         `json:"answer_id,omitempty"`
	Title          string         `json:"title,omitempty"`
	Pages          []BookPage     `json:"pages,omitempty"`
}

type PickOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Image string `json:"image"`
}

type BookPage struct {
	Page     int           `json:"page"`
	Image    string        `json:"image"`
	Text     string        `json:"text"`
	Audio    string        `json:"audio,omitempty"`
	Hotspots []BookHotspot `json:"hotspots,omitempty"`
}

type BookHotspot struct {
	Word  string  `json:"word"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Audio string  `json:"audio,omitempty"`
}

type RewardConfig struct {
	Stars     int    `json:"stars"`
	StickerID string `json:"sticker_id,omitempty"`
}

// LoadFile reads and validates a manifest.json file from disk.
func LoadFile(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("validate manifest %s: %w", path, err)
	}
	return &m, nil
}

// Validate enforces the v1 manifest contract and asset path safety.
func (m *Manifest) Validate() error {
	if m == nil {
		return errors.New("manifest is nil")
	}
	if m.SchemaVersion != CurrentSchemaVersion {
		return fmt.Errorf("unsupported schema_version %d (expected %d)", m.SchemaVersion, CurrentSchemaVersion)
	}
	if strings.TrimSpace(m.LessonID) == "" {
		return errors.New("lesson_id is required")
	}
	if strings.TrimSpace(m.Title) == "" {
		return errors.New("title is required")
	}
	if err := ValidateAssetRelPath(m.Cover); err != nil {
		return fmt.Errorf("cover: %w", err)
	}
	if m.Media.VideoCutSec < 0 {
		return errors.New("media.video_cut_sec must be >= 0")
	}
	if m.Media.DurationSec > 0 && m.Media.VideoCutSec > m.Media.DurationSec+1.0 {
		return fmt.Errorf("media.video_cut_sec (%.2f) exceeds duration_sec (%.2f)", m.Media.VideoCutSec, m.Media.DurationSec)
	}
	if len(m.Activities) == 0 {
		return errors.New("activities must contain at least one activity")
	}

	seenIDs := make(map[string]struct{}, len(m.Activities))
	for idx, act := range m.Activities {
		if strings.TrimSpace(act.ID) == "" {
			return fmt.Errorf("activities[%d].id is required", idx)
		}
		if _, dup := seenIDs[act.ID]; dup {
			return fmt.Errorf("duplicate activity id %q", act.ID)
		}
		seenIDs[act.ID] = struct{}{}

		switch act.Type {
		case "speak_card":
			if strings.TrimSpace(act.Word) == "" {
				return fmt.Errorf("activity %q: speak_card requires word", act.ID)
			}
			for _, p := range []string{act.Image, act.AudioNormal, act.AudioSlow} {
				if err := ValidateAssetRelPath(p); err != nil {
					return fmt.Errorf("activity %q: %w", act.ID, err)
				}
			}
		case "listen_pick":
			if len(act.Options) < 2 {
				return fmt.Errorf("activity %q: listen_pick requires at least 2 options", act.ID)
			}
			if err := ValidateAssetRelPath(act.PromptAudio); err != nil {
				return fmt.Errorf("activity %q: %w", act.ID, err)
			}
			foundAnswer := false
			for _, opt := range act.Options {
				if opt.ID == "" {
					return fmt.Errorf("activity %q: option id required", act.ID)
				}
				if opt.ID == act.AnswerID {
					foundAnswer = true
				}
				if err := ValidateAssetRelPath(opt.Image); err != nil {
					return fmt.Errorf("activity %q option %q: %w", act.ID, opt.ID, err)
				}
			}
			if !foundAnswer {
				return fmt.Errorf("activity %q: answer_id %q not found in options", act.ID, act.AnswerID)
			}
		case "picture_book":
			if len(act.Pages) == 0 {
				return fmt.Errorf("activity %q: picture_book requires at least 1 page", act.ID)
			}
			for pIdx, p := range act.Pages {
				if p.Image == "" {
					return fmt.Errorf("activity %q page %d: image is required", act.ID, pIdx)
				}
				if err := ValidateAssetRelPath(p.Image); err != nil {
					return fmt.Errorf("activity %q page %d: %w", act.ID, pIdx, err)
				}
				if err := ValidateAssetRelPath(p.Audio); err != nil {
					return fmt.Errorf("activity %q page %d: %w", act.ID, pIdx, err)
				}
				for _, hs := range p.Hotspots {
					if err := ValidateAssetRelPath(hs.Audio); err != nil {
						return fmt.Errorf("activity %q page %d hotspot %q: %w", act.ID, pIdx, hs.Word, err)
					}
				}
			}
		default:
			return fmt.Errorf("activity %q: unsupported type %q", act.ID, act.Type)
		}
	}
	if m.Reward.Stars <= 0 {
		m.Reward.Stars = 3
	}
	return nil
}

// ValidateAssetRelPath ensures a relative asset path cannot traverse above its lesson directory.
func ValidateAssetRelPath(p string) error {
	if p == "" {
		return nil
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") || strings.Contains(p, "\\") {
		return fmt.Errorf("invalid asset path %q", p)
	}
	cleaned := filepath.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return fmt.Errorf("path traversal rejected: %q", p)
	}
	return nil
}

// SidecarDirForVideo returns <videoDir>/.lesson/<stem> if manifest.json exists.
func SidecarDirForVideo(videoHostPath string) (string, bool) {
	if videoHostPath == "" {
		return "", false
	}
	dir := filepath.Dir(videoHostPath)
	base := filepath.Base(videoHostPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		return "", false
	}
	candidate := filepath.Join(dir, ".lesson", stem)
	info, err := os.Stat(filepath.Join(candidate, "manifest.json"))
	if err != nil || info.IsDir() {
		return "", false
	}
	return candidate, true
}
