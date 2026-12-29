package room

import (
	"strings"
	"testing"
)

func TestEnsureRoomAndQR(t *testing.T) {
	hub := NewHub()
	r1 := hub.EnsureRoom("1001")
	if r1.Code != "1001" {
		t.Fatalf("expected room 1001, got %s", r1.Code)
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
