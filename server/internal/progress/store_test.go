package progress

import "testing"

func TestRecordCompletionPersists(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	snap, err := store.RecordCompletion("demo-1", "Hello Colors", 3, "sticker_a")
	if err != nil {
		t.Fatalf("record completion: %v", err)
	}
	if snap.TotalStars != 3 || len(snap.Stickers) != 1 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// Re-open from disk to confirm atomic persistence
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	snap2 := reopened.Snapshot()
	if snap2.TotalStars != 3 {
		t.Fatalf("expected 3 persisted stars, got %d", snap2.TotalStars)
	}
	rec, ok := reopened.GetLesson("demo-1")
	if !ok || rec.PlayCount != 1 || rec.StickerID != "sticker_a" {
		t.Fatalf("unexpected persisted record: %+v (ok=%v)", rec, ok)
	}
}
