package room

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"rsc.io/qr"
)

// Envelope is the standard JSON frame exchanged over /ws/room/{code}.
type Envelope struct {
	Type    string          `json:"type"`
	Sender  string          `json:"sender,omitempty"`
	Ts      int64           `json:"ts"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// RoomInfo summarizes a room for REST inspection.
type RoomInfo struct {
	Code           string          `json:"code"`
	TVCount        int             `json:"tv_count"`
	CompanionCount int             `json:"companion_count"`
	State          json.RawMessage `json:"state,omitempty"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type peer struct {
	role string
	conn *websocket.Conn
	send chan []byte
}

type roomEntry struct {
	code      string
	peers     map[*peer]struct{}
	lastState json.RawMessage
	updatedAt time.Time
}

// Hub manages LAN pairing rooms and broadcasts real-time events between TV and Companion peers.
type Hub struct {
	mu    sync.RWMutex
	rooms map[string]*roomEntry
}

func NewHub() *Hub {
	return &Hub{
		rooms: make(map[string]*roomEntry),
	}
}

// EnsureRoom returns an existing room or creates one (using preferredCode if valid 4-digit).
func (h *Hub) EnsureRoom(preferredCode string) RoomInfo {
	h.mu.Lock()
	defer h.mu.Unlock()

	code := sanitizeCode(preferredCode)
	if code == "" {
		code = h.generateCodeLocked()
	}
	r, ok := h.rooms[code]
	if !ok {
		r = &roomEntry{
			code:      code,
			peers:     make(map[*peer]struct{}),
			updatedAt: time.Now().UTC(),
		}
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

	h.mu.Lock()
	r, ok := h.rooms[code]
	if !ok {
		r = &roomEntry{
			code:      code,
			peers:     make(map[*peer]struct{}),
			updatedAt: time.Now().UTC(),
		}
		h.rooms[code] = r
	}
	r.peers[p] = struct{}{}
	r.updatedAt = time.Now().UTC()
	initialState := append([]byte(nil), r.lastState...)
	h.mu.Unlock()

	done := make(chan struct{})
	go writePump(p, done)

	// Send current TV state snapshot immediately to newly connected peer.
	if len(initialState) > 0 {
		h.sendToPeer(p, Envelope{
			Type:    "state.sync",
			Sender:  "engine",
			Ts:      time.Now().UnixMilli(),
			Payload: initialState,
		})
	}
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
				cur.updatedAt = time.Now().UTC()
			}
			h.mu.Unlock()
		}
		h.broadcast(code, env, p)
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
	return RoomInfo{
		Code:           r.code,
		TVCount:        tvCount,
		CompanionCount: compCount,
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
