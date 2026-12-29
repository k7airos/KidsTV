package room

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEnsureRoomAndQR(t *testing.T) {
	hub := NewHub()
	r1 := hub.EnsureRoom("1001")
	if r1.Code != "1001" {
		t.Fatalf("expected room 1001, got %s", r1.Code)
	}
	if r1.ControlMode != ControlModeAutonomous || r1.StateVersion != 1 {
		t.Fatalf("expected autonomous v1, got mode=%s v=%d", r1.ControlMode, r1.StateVersion)
	}
	r2 := hub.EnsureRoom("")
	if len(r2.Code) != 4 {
		t.Fatalf("expected 4-digit generated code, got %q", r2.Code)
	}
	svg, err := RenderQRSVG("http://example.local:8097/c/1001")
	if err != nil {
		t.Fatalf("render QR SVG: %v", err)
	}
	if !strings.Contains(string(svg), "<svg") || !strings.Contains(string(svg), "<path") {
		t.Fatalf("unexpected QR SVG output")
	}
}

func TestOptimisticLockAndLeaseExpiration(t *testing.T) {
	hub := NewHub()
	hub.SetDefaultLease(120 * time.Millisecond)

	var expiredCount int32
	hub.OnLeaseExpired = func(info RoomInfo) {
		atomic.AddInt32(&expiredCount, 1)
	}

	r0 := hub.EnsureRoom("1001")
	card := &InjectedCard{
		CardID:       "card_1",
		Title:        "小互动",
		Prompt:       "点一点小月亮",
		AllowDismiss: true,
		CreatedAt:    time.Now().UTC(),
	}

	// Acquire AI guided mode with matching version
	r1, err := hub.AcquireOrRenewAI("1001", r0.StateVersion, card, true)
	if err != nil {
		t.Fatalf("acquire ai failed: %v", err)
	}
	if r1.ControlMode != ControlModeAIGuided || r1.StateVersion != r0.StateVersion+1 || r1.InjectedCard == nil {
		t.Fatalf("unexpected r1: %+v", r1)
	}

	// Stale expected_version must return VersionConflictError
	if _, err := hub.AcquireOrRenewAI("1001", r0.StateVersion, nil, false); err == nil {
		t.Fatalf("expected version conflict error")
	} else if vce, ok := IsVersionConflict(err); !ok || vce.Current != r1.StateVersion {
		t.Fatalf("expected VersionConflictError with current=%d, got %v", r1.StateVersion, err)
	}

	// Watchdog reverts expired lease back to autonomous automatically
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hub.StartLeaseWatchdog(ctx, 30*time.Millisecond)

	deadline := time.Now().Add(800 * time.Millisecond)
	for time.Now().Before(deadline) {
		cur, _ := hub.GetRoom("1001")
		if cur.ControlMode == ControlModeAutonomous && cur.InjectedCard == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	cur, _ := hub.GetRoom("1001")
	if cur.ControlMode != ControlModeAutonomous || cur.InjectedCard != nil {
		t.Fatalf("expected lease expiry to revert to autonomous and clear card, got %+v", cur)
	}
	if atomic.LoadInt32(&expiredCount) != 1 {
		t.Fatalf("expected OnLeaseExpired once, got %d", expiredCount)
	}
}

func TestReleaseControl(t *testing.T) {
	hub := NewHub()
	r0 := hub.EnsureRoom("1001")
	r1, err := hub.AcquireOrRenewAI("1001", r0.StateVersion, &InjectedCard{CardID: "c1", Prompt: "Hi"}, true)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := hub.ReleaseControl("1001", r1.StateVersion)
	if err != nil {
		t.Fatal(err)
	}
	if r2.ControlMode != ControlModeAutonomous || r2.InjectedCard != nil || r2.AILeaseUntil != nil {
		t.Fatalf("expected clean autonomous release, got %+v", r2)
	}
}
