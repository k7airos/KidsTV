package events

import (
	"os"
	"testing"
	"time"
)

func TestAppendListReloadAndMilestones(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open events store: %v", err)
	}

	e1, err := st.Append(Event{
		RoomCode:     "1001",
		LessonID:     "demo-1",
		SourceDevice: "tv",
		Type:         "lesson.started",
		Payload:      map[string]interface{}{"title": "Hello Colors"},
	})
	if err != nil {
		t.Fatalf("append e1: %v", err)
	}
	if e1.Seq != 1 || !e1.Milestone {
		t.Fatalf("unexpected e1: %+v", e1)
	}

	e2, err := st.Append(Event{
		RoomCode:     "1001",
		LessonID:     "demo-1",
		ActivityID:   "act_1",
		SourceDevice: "companion",
		Type:         "card.tapped",
		Payload:      map[string]interface{}{"chosen_id": "opt_1", "expected_id": "opt_1", "correct": true, "latency_ms": 1200},
	})
	if err != nil {
		t.Fatalf("append e2: %v", err)
	}
	if e2.Seq != 2 || e2.Milestone {
		t.Fatalf("unexpected e2: %+v", e2)
	}

	// Cursor query since=1
	after1 := st.List("1001", 1, 10, false)
	if len(after1) != 1 || after1[0].Seq != 2 {
		t.Fatalf("expected 1 event after seq 1, got %+v", after1)
	}

	// Milestone-only filter
	milestones := st.List("1001", 0, 10, true)
	if len(milestones) != 1 || milestones[0].Type != "lesson.started" {
		t.Fatalf("expected 1 milestone, got %+v", milestones)
	}

	// Reload from disk preserves monotonic seq
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen events store: %v", err)
	}
	e3, err := reopened.Append(Event{
		RoomCode:     "1001",
		LessonID:     "demo-1",
		SourceDevice: "tv",
		Type:         "lesson.completed",
		Payload:      map[string]interface{}{"stars": 3},
	})
	if err != nil {
		t.Fatalf("append e3: %v", err)
	}
	if e3.Seq != 3 || !e3.Milestone {
		t.Fatalf("expected seq=3 milestone after reopen, got %+v", e3)
	}

	summary := reopened.Summary("1001")
	if summary.CardTapCount != 1 || summary.CardCorrectCount != 1 || summary.AvgLatencyMs != 1200 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestSaveClipPathSafetyAndTTLCleanup(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	clipOld, err := st.SaveClip("1001", ".wav", []byte("RIFF-old-clip"))
	if err != nil {
		t.Fatalf("save old clip: %v", err)
	}
	clipNew, err := st.SaveClip("1001", "webm", []byte("WEBM-new-clip"))
	if err != nil {
		t.Fatalf("save new clip: %v", err)
	}

	oldPath, err := st.ClipPath(clipOld)
	if err != nil {
		t.Fatalf("clip path old: %v", err)
	}
	// Backdate clipOld by 8 days (> 7d TTL)
	eightDaysAgo := time.Now().UTC().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(oldPath, eightDaysAgo, eightDaysAgo); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	// Traversal must be rejected
	if _, err := st.ClipPath("../events.jsonl"); err == nil {
		t.Fatalf("expected path traversal rejection")
	}

	removed, err := st.CleanupExpiredClips(7*24*time.Hour, time.Now().UTC())
	if err != nil {
		t.Fatalf("cleanup clips: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 expired clip removed, got %d", removed)
	}
	if _, err := st.ClipPath(clipOld); err == nil {
		t.Fatalf("expected expired clip to be deleted")
	}
	if _, err := st.ClipPath(clipNew); err != nil {
		t.Fatalf("expected fresh clip to remain, got err: %v", err)
	}
}
