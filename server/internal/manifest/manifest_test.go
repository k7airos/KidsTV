package manifest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDemoManifest(t *testing.T) {
	m, err := LoadFile(filepath.Join("..", "..", "..", "examples", "demo-lesson", "manifest.json"))
	if err != nil {
		t.Fatalf("expected valid demo manifest, got error: %v", err)
	}
	if m.LessonID != "demo/hello-colors/01" {
		t.Fatalf("unexpected lesson_id: %s", m.LessonID)
	}
	if len(m.Activities) != 4 {
		t.Fatalf("expected 4 activities, got %d", len(m.Activities))
	}
}

func TestValidateRejectsTraversalAndBadAnswer(t *testing.T) {
	bad := &Manifest{
		SchemaVersion: 1,
		LessonID:      "bad-1",
		Title:         "Bad Lesson",
		Activities: []Activity{
			{
				ID:    "a1",
				Type:  "speak_card",
				Word:  "cat",
				Image: "../../etc/passwd",
			},
		},
	}
	if err := bad.Validate(); err == nil {
		t.Fatalf("expected path traversal validation failure")
	}

	badPick := &Manifest{
		SchemaVersion: 1,
		LessonID:      "bad-2",
		Title:         "Bad Pick",
		Activities: []Activity{
			{
				ID:   "a2",
				Type: "listen_pick",
				Options: []PickOption{
					{ID: "o1", Label: "red", Image: "cards/red.svg"},
					{ID: "o2", Label: "blue", Image: "cards/blue.svg"},
				},
				AnswerID: "missing",
			},
		},
	}
	if err := badPick.Validate(); err == nil {
		t.Fatalf("expected answer_id mismatch failure")
	}
}

func TestSidecarDirForVideo(t *testing.T) {
	tmp := t.TempDir()
	videoPath := filepath.Join(tmp, "01.mp4")
	sidecar := filepath.Join(tmp, ".lesson", "01")
	if err := os.MkdirAll(sidecar, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidecar, "manifest.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got, ok := SidecarDirForVideo(videoPath)
	if !ok || got != sidecar {
		t.Fatalf("expected sidecar %s, got %s (ok=%v)", sidecar, got, ok)
	}
}

func TestValidateCoverPathSafety(t *testing.T) {
	good := &Manifest{
		SchemaVersion: 1,
		LessonID:      "ok-cover",
		Title:         "Good Cover",
		Cover:         "cover.webp",
		Activities: []Activity{
			{ID: "a1", Type: "speak_card", Word: "sun"},
		},
	}
	if err := good.Validate(); err != nil {
		t.Fatalf("expected valid cover, got %v", err)
	}

	bad := &Manifest{
		SchemaVersion: 1,
		LessonID:      "bad-cover",
		Title:         "Bad Cover",
		Cover:         "../secret.webp",
		Activities: []Activity{
			{ID: "a1", Type: "speak_card", Word: "sun"},
		},
	}
	if err := bad.Validate(); err == nil {
		t.Fatalf("expected cover traversal rejection")
	}
}
