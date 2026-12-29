package room

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"rsc.io/qr"
)

const (
	ControlModeAutonomous = "autonomous"
	ControlModeAIGuided   = "ai_guided"
	DefaultAILease        = 15 * time.Second
)

// VersionConflictError indicates an optimistic locking mismatch on room state_version.
type VersionConflictError struct {
	Expected int64
	Current  int64
	Room     RoomInfo
}

func (e *VersionConflictError) Error() string {
	return fmt.Sprintf("state_version conflict: expected %d, current %d", e.Expected, e.Current)
}

// IsVersionConflict checks whether err is a VersionConflictError and extracts it.
func IsVersionConflict(err error) (*VersionConflictError, bool) {
	var vce *VersionConflictError
	if errors.As(err, &vce) {
		return vce, true
	}
	return nil, false
}

// Envelope is the standard JSON frame exchanged over /ws/room/{code}.
type Envelope struct {
	Type    string          `json:"type"`
	Sender  string          `json:"sender,omitempty"`
	Ts      int64           `json:"ts"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// InjectedOption represents one child-friendly option on an AI-injected card.
type InjectedOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Emoji string `json:"emoji,omitempty"`
	Image string `json:"image,omitempty"`
}

// InjectedCard represents a temporary AI-injected interactive card synchronized across TV & Companion.
type InjectedCard struct {
	CardID       string           `json:"card_id"`
	Title        string           `json:"title,omitempty"`
	Prompt       string           `json:"prompt"`
	Word         string           `json:"word,omitempty"`
	Zh           string           `json:"zh,omitempty"`
	Options      []InjectedOption `json:"options,omitempty"`
	AnswerID     string           `json:"answer_id,omitempty"`
	AudioURL     string           `json:"audio_url,omitempty"`
	AllowDismiss bool             `json:"allow_dismiss"`
	CreatedAt    time.Time        `json:"created_at"`
}

// RoomInfo summarizes a room for REST / Agent inspection.
type RoomInfo struct {
	Code           string          `json:"code"`
	TVCount        int             `json:"tv_count"`
	CompanionCount int             `json:"companion_count"`
	StateVersion   int64           `json:"state_version"`
	ControlMode    string          `json:"control_mode"`
	AILeaseUntil   *time.Time      `json:"ai_lease_until,omitempty"`
	InjectedCard   *InjectedCard   `json:"injected_card,omitempty"`
	State          json.RawMessage `json:"state,omitempty"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type peer struct {
	role string
	conn *websocket.Conn
	send chan []byte
}

type roomEntry struct {
	code         string
	peers        map[*peer]struct{}
	lastState    json.RawMessage
	stateVersion int64
	controlMode  string
	aiLeaseUntil time.Time
	injectedCard *InjectedCard
	updatedAt    time.Time
}

// Hub manages LAN pairing rooms, real-time WS broadcast, optimistic locking, and AI lease watchdog.
type Hub struct {
	mu           sync.RWMutex
	rooms        map[string]*roomEntry
	defaultLease time.Duration

	// Optional hooks invoked outside Hub lock when WS events arrive or AI leases expire.
	OnPeerEvent    func(roomCode, role string, env Envelope)
	OnLeaseExpired func(info RoomInfo)
}

func NewHub() *Hub {
	return &Hub{
		rooms:        make(map[string]*roomEntry),
		defaultLease: DefaultAILease,
	}
}

// SetDefaultLease overrides the AI guided heartbeat lease duration (mainly for config or tests).
func (h *Hub) SetDefaultLease(d time.Duration) {
	if d <= 0 {
		return
	}
	h.mu.Lock()
	h.defaultLease = d
	h.mu.Unlock()
}

// DefaultLease returns the configured AI lease duration.
func (h *Hub) DefaultLease() time.Duration {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.defaultLease <= 0 {
		return DefaultAILease
	}
	return h.defaultLease
}

func newRoomEntry(code string, now time.Time) *roomEntry {
	return &roomEntry{
		code:         code,
		peers:        make(map[*peer]struct{}),
		stateVersion: 1,
		controlMode:  ControlModeAutonomous,
		updatedAt:    now,
	}
}

// EnsureRoom returns an existing room or creates one (using preferredCode if valid).
func (h *Hub) EnsureRoom(preferredCode string) RoomInfo {
	h.mu.Lock()
	defer h.mu.Unlock()

	code := sanitizeCode(preferredCode)
	if code == "" {
		code = h.generateCodeLocked()
	}
	r, ok := h.rooms[code]
	if !ok {
		r = newRoomEntry(code, time.Now().UTC())
		h.rooms[code] = r
	}
	return snapshotRoomLocked(r)
}

// GetRoom returns room metadata if it exists.
func (h *Hub) GetRoom(code string) (RoomInfo, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	r, ok := h.rooms[sanitizeCode(code)]
	if !ok {
		return RoomInfo{}, false
	}
	return snapshotRoomLocked(r), true
}

// AcquireOrRenewAI verifies optional expectedVersion, enters/renews ai_guided with a fresh lease,
// optionally installs an InjectedCard (when setCard is true), and bumps state_version.
func (h *Hub) AcquireOrRenewAI(code string, expectedVersion int64, card *InjectedCard, setCard bool) (RoomInfo, error) {
	now := time.Now().UTC()
	h.mu.Lock()
	cleanCode := sanitizeCode(code)
	if cleanCode == "" {
		cleanCode = "1001"
	}
	r, ok := h.rooms[cleanCode]
	if !ok {
		r = newRoomEntry(cleanCode, now)
		h.rooms[cleanCode] = r
	}
	if expectedVersion > 0 && expectedVersion != r.stateVersion {
		snap := snapshotRoomLocked(r)
		h.mu.Unlock()
		return RoomInfo{}, &VersionConflictError{
			Expected: expectedVersion,
			Current:  snap.StateVersion,
			Room:     snap,
		}
	}
	lease := h.defaultLease
	if lease <= 0 {
		lease = DefaultAILease
	}
	r.controlMode = ControlModeAIGuided
	r.aiLeaseUntil = now.Add(lease)
	if setCard {
		if card != nil {
			cp := *card
			if len(card.Options) > 0 {
				cp.Options = append([]InjectedOption(nil), card.Options...)
			}
			r.injectedCard = &cp
		} else {
			r.injectedCard = nil
		}
	}
	r.stateVersion++
	r.updatedAt = now
	snap := snapshotRoomLocked(r)
	h.mu.Unlock()

	h.broadcastControlSnapshot(snap, "agent_command")
	return snap, nil
}

// ReleaseControl checks optional expectedVersion, reverts to autonomous mode, clears any injected card,
// increments state_version, and broadcasts room.control to all peers.
func (h *Hub) ReleaseControl(code string, expectedVersion int64) (RoomInfo, error) {
	now := time.Now().UTC()
	h.mu.Lock()
	cleanCode := sanitizeCode(code)
	if cleanCode == "" {
		cleanCode = "1001"
	}
	r, ok := h.rooms[cleanCode]
	if !ok {
		r = newRoomEntry(cleanCode, now)
		h.rooms[cleanCode] = r
	}
	if expectedVersion > 0 && expectedVersion != r.stateVersion {
		snap := snapshotRoomLocked(r)
		h.mu.Unlock()
		return RoomInfo{}, &VersionConflictError{
			Expected: expectedVersion,
			Current:  snap.StateVersion,
			Room:     snap,
		}
	}
	r.controlMode = ControlModeAutonomous
	r.aiLeaseUntil = time.Time{}
	r.injectedCard = nil
	r.stateVersion++
	r.updatedAt = now
	snap := snapshotRoomLocked(r)
	h.mu.Unlock()

	h.broadcastControlSnapshot(snap, "release_control")
	return snap, nil
}

// ClearInjectedCard removes an active temporary card (e.g. once answered/dismissed by the child).
func (h *Hub) ClearInjectedCard(code, reason string) (RoomInfo, bool) {
	now := time.Now().UTC()
	h.mu.Lock()
	r, ok := h.rooms[sanitizeCode(code)]
	if !ok || r.injectedCard == nil {
		h.mu.Unlock()
		return RoomInfo{}, false
	}
	r.injectedCard = nil
	r.stateVersion++
	r.updatedAt = now
	snap := snapshotRoomLocked(r)
	h.mu.Unlock()

	h.broadcastControlSnapshot(snap, reason)
	return snap, true
}

// BroadcastAgentCommand sends a server/agent envelope to every peer in the room.
func (h *Hub) BroadcastAgentCommand(code string, env Envelope) {
	if env.Sender == "" {
		env.Sender = "agent"
	}
	if env.Ts == 0 {
		env.Ts = time.Now().UnixMilli()
	}
	h.broadcast(sanitizeCode(code), env, nil)
}

// ExpireLeases scans all rooms and auto-reverts any expired ai_guided leases back to autonomous.
func (h *Hub) ExpireLeases(now time.Time) []RoomInfo {
	var expired []RoomInfo
	h.mu.Lock()
	for _, r := range h.rooms {
		if r.controlMode == ControlModeAIGuided && !r.aiLeaseUntil.IsZero() && now.After(r.aiLeaseUntil) {
			r.controlMode = ControlModeAutonomous
			r.aiLeaseUntil = time.Time{}
			r.injectedCard = nil
			r.stateVersion++
			r.updatedAt = now
			expired = append(expired, snapshotRoomLocked(r))
		}
	}
	hook := h.OnLeaseExpired
	h.mu.Unlock()

	for _, snap := range expired {
		h.broadcastControlSnapshot(snap, "lease_expired")
		if hook != nil {
			hook(snap)
		}
	}
	return expired
}

// StartLeaseWatchdog periodically expires stale ai_guided leases so kids never get stuck.
func (h *Hub) StartLeaseWatchdog(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				h.ExpireLeases(now.UTC())
			}
		}
	}()
}

// ServePeer upgrades an established WebSocket connection into a room peer loop.
func (h *Hub) ServePeer(code, role string, conn *websocket.Conn) {
	if role != "tv" && role != "companion" {
		role = "companion"
	}
	code = sanitizeCode(code)
	if code == "" {
		code = "1001"
	}

	p := &peer{
		role: role,
		conn: conn,
		send: make(chan []byte, 32),
	}

	now := time.Now().UTC()
	h.mu.Lock()
	r, ok := h.rooms[code]
	if !ok {
		r = newRoomEntry(code, now)
		h.rooms[code] = r
	}
	r.peers[p] = struct{}{}
	r.updatedAt = now
	initialState := append([]byte(nil), r.lastState...)
	initialControl := snapshotRoomLocked(r)
	h.mu.Unlock()

	done := make(chan struct{})
	go writePump(p, done)

	// Send current TV state snapshot & control state immediately to newly connected peer.
	if len(initialState) > 0 {
		h.sendToPeer(p, Envelope{
			Type:    "state.sync",
			Sender:  "engine",
			Ts:      time.Now().UnixMilli(),
			Payload: initialState,
		})
	}
	h.sendControlToPeer(p, initialControl, "sync")
	h.broadcastPeerCounts(code)

	conn.SetReadLimit(64 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))

		var env Envelope
		if err := json.Unmarshal(msg, &env); err != nil || env.Type == "" {
			continue
		}
		if env.Sender == "" {
			env.Sender = role
		}
		if env.Ts == 0 {
			env.Ts = time.Now().UnixMilli()
		}
		if env.Type == "ping" {
			h.sendToPeer(p, Envelope{Type: "pong", Sender: "engine", Ts: time.Now().UnixMilli()})
			continue
		}
		if env.Type == "state.sync" && len(env.Payload) > 0 {
			h.mu.Lock()
			if cur, exists := h.rooms[code]; exists {
				cur.lastState = append([]byte(nil), env.Payload...)
				cur.stateVersion++
				cur.updatedAt = time.Now().UTC()
			}
			h.mu.Unlock()
		}
		if env.Type == "injected.dismiss" || env.Type == "injected.completed" {
			h.ClearInjectedCard(code, env.Type)
		}
		h.broadcast(code, env, p)

		h.mu.RLock()
		onPeer := h.OnPeerEvent
		h.mu.RUnlock()
		if onPeer != nil {
			onPeer(code, role, env)
		}
	}

	h.mu.Lock()
	if cur, exists := h.rooms[code]; exists {
		delete(cur.peers, p)
		cur.updatedAt = time.Now().UTC()
	}
	h.mu.Unlock()

	close(p.send)
	<-done
	h.broadcastPeerCounts(code)
}

func (h *Hub) broadcastControlSnapshot(info RoomInfo, reason string) {
	payload, _ := json.Marshal(map[string]interface{}{
		"code":           info.Code,
		"state_version":  info.StateVersion,
		"control_mode":   info.ControlMode,
		"ai_lease_until": info.AILeaseUntil,
		"injected_card":  info.InjectedCard,
		"reason":         reason,
	})
	h.broadcast(info.Code, Envelope{
		Type:    "room.control",
		Sender:  "engine",
		Ts:      time.Now().UnixMilli(),
		Payload: payload,
	}, nil)
}

func (h *Hub) sendControlToPeer(p *peer, info RoomInfo, reason string) {
	payload, _ := json.Marshal(map[string]interface{}{
		"code":           info.Code,
		"state_version":  info.StateVersion,
		"control_mode":   info.ControlMode,
		"ai_lease_until": info.AILeaseUntil,
		"injected_card":  info.InjectedCard,
		"reason":         reason,
	})
	h.sendToPeer(p, Envelope{
		Type:    "room.control",
		Sender:  "engine",
		Ts:      time.Now().UnixMilli(),
		Payload: payload,
	})
}

func (h *Hub) broadcastPeerCounts(code string) {
	info, ok := h.GetRoom(code)
	if !ok {
		return
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"code":            info.Code,
		"tv_count":        info.TVCount,
		"companion_count": info.CompanionCount,
	})
	h.broadcast(code, Envelope{
		Type:    "room.peers",
		Sender:  "engine",
		Ts:      time.Now().UnixMilli(),
		Payload: payload,
	}, nil)
}

func (h *Hub) broadcast(code string, env Envelope, exclude *peer) {
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	h.mu.RLock()
	r, ok := h.rooms[code]
	if !ok {
		h.mu.RUnlock()
		return
	}
	targets := make([]*peer, 0, len(r.peers))
	for p := range r.peers {
		if p == exclude {
			continue
		}
		targets = append(targets, p)
	}
	h.mu.RUnlock()

	for _, p := range targets {
		select {
		case p.send <- raw:
		default:
		}
	}
}

func (h *Hub) sendToPeer(p *peer, env Envelope) {
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	select {
	case p.send <- raw:
	default:
	}
}

func writePump(p *peer, done chan struct{}) {
	defer close(done)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	defer p.conn.Close()

	for {
		select {
		case msg, ok := <-p.send:
			_ = p.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = p.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := p.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = p.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := p.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func snapshotRoomLocked(r *roomEntry) RoomInfo {
	tvCount, compCount := 0, 0
	for p := range r.peers {
		if p.role == "tv" {
			tvCount++
		} else {
			compCount++
		}
	}
	var leasePtr *time.Time
	if !r.aiLeaseUntil.IsZero() {
		t := r.aiLeaseUntil
		leasePtr = &t
	}
	var cardCopy *InjectedCard
	if r.injectedCard != nil {
		c := *r.injectedCard
		if len(r.injectedCard.Options) > 0 {
			c.Options = append([]InjectedOption(nil), r.injectedCard.Options...)
		}
		cardCopy = &c
	}
	mode := r.controlMode
	if mode == "" {
		mode = ControlModeAutonomous
	}
	return RoomInfo{
		Code:           r.code,
		TVCount:        tvCount,
		CompanionCount: compCount,
		StateVersion:   r.stateVersion,
		ControlMode:    mode,
		AILeaseUntil:   leasePtr,
		InjectedCard:   cardCopy,
		State:          append([]byte(nil), r.lastState...),
		UpdatedAt:      r.updatedAt,
	}
}

func (h *Hub) generateCodeLocked() string {
	for i := 0; i < 32; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(9000))
		if err != nil {
			return "1001"
		}
		code := fmt.Sprintf("%04d", 1000+n.Int64())
		if _, exists := h.rooms[code]; !exists {
			return code
		}
	}
	return "1001"
}

func sanitizeCode(raw string) string {
	out := make([]byte, 0, 8)
	for i := 0; i < len(raw) && len(out) < 8; i++ {
		ch := raw[i]
		if (ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') {
			out = append(out, ch)
		}
	}
	return string(out)
}

// RenderQRSVG generates an offline vector QR code SVG using pure Go.
func RenderQRSVG(content string) ([]byte, error) {
	code, err := qr.Encode(content, qr.M)
	if err != nil {
		return nil, err
	}
	size := code.Size
	quiet := 4
	total := size + quiet*2
	var buf bytes.Buffer
	fmt.Fprintf(&buf, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, total, total)
	fmt.Fprintf(&buf, `<rect width="%d" height="%d" fill="#FFFFFF"/>`, total, total)
	buf.WriteString(`<path fill="#0F172A" d="`)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if code.Black(x, y) {
				fmt.Fprintf(&buf, "M%d,%dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	buf.WriteString(`"/></svg>`)
	return buf.Bytes(), nil
}
