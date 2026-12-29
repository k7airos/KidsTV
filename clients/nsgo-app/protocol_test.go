package main

import "testing"

func TestCompanionWebSocketURL(t *testing.T) {
	c := NewCompanionClient("http://example.local:8097/", "1001")
	got, err := c.WebSocketURL()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ws://example.local:8097/ws/room/1001?role=companion"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	cTLS := NewCompanionClient("https://kidstv.example.com", "2026")
	gotTLS, err := cTLS.WebSocketURL()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantTLS := "wss://kidstv.example.com/ws/room/2026?role=companion"
	if gotTLS != wantTLS {
		t.Fatalf("got %q, want %q", gotTLS, wantTLS)
	}
}
