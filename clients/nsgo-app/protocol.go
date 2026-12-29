package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Envelope mirrors the KidsTV Companion Engine /ws/room/{code} contract.
type Envelope struct {
	Type    string          `json:"type"`
	Sender  string          `json:"sender,omitempty"`
	Ts      int64           `json:"ts"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// RoomState mirrors state.sync payloads pushed by the TV stage.
type RoomState struct {
	Phase         string  `json:"phase"`
	RoomCode      string  `json:"room_code"`
	LessonKey     string  `json:"lesson_key"`
	LessonTitle   string  `json:"lesson_title"`
	ManifestURL   string  `json:"manifest_url"`
	VideoCutSec   float64 `json:"video_cut_sec"`
	ActivityIndex int     `json:"activity_index"`
	ActivityCount int     `json:"activity_count"`
	ActivityID    string  `json:"activity_id"`
	ActivityType  string  `json:"activity_type"`
	BookPage      int     `json:"book_page"`
	StarsEarned   int     `json:"stars_earned"`
}

type FeedbackEvent struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Stars   int    `json:"stars"`
}

type RoomPeers struct {
	Code           string `json:"code"`
	TVCount        int    `json:"tv_count"`
	CompanionCount int    `json:"companion_count"`
}

// CompanionClient speaks REST + WebSocket to a KidsTV Companion Engine (:8097).
type CompanionClient struct {
	baseURL  string
	roomCode string
	httpCli  *http.Client

	mu   sync.Mutex
	conn *websocket.Conn
}

func NewCompanionClient(baseURL, roomCode string) *CompanionClient {
	return &CompanionClient{
		baseURL:  strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		roomCode: strings.TrimSpace(roomCode),
		httpCli:  &http.Client{Timeout: 8 * time.Second},
	}
}

func (c *CompanionClient) WebSocketURL() (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", err
	}
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	u.Path = "/ws/room/" + url.PathEscape(c.roomCode)
	q := u.Query()
	q.Set("role", "companion")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (c *CompanionClient) CheckHealth() (string, error) {
	resp, err := c.httpCli.Get(c.baseURL + "/healthz")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var body struct {
		Status  string `json:"status"`
		Mode    string `json:"mode"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s (%s v%s)", body.Status, body.Mode, body.Version), nil
}

func (c *CompanionClient) Connect(
	onState func(RoomState),
	onFeedback func(FeedbackEvent),
	onPeers func(RoomPeers),
	onError func(error),
) error {
	wsURL, err := c.WebSocketURL()
	if err != nil {
		return err
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return err
	}
	c.mu.Lock()
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.conn = conn
	c.mu.Unlock()

	go func() {
		defer conn.Close()
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				if onError != nil {
					onError(err)
				}
				return
			}
			var env Envelope
			if json.Unmarshal(raw, &env) != nil {
				continue
			}
			switch env.Type {
			case "state.sync":
				var st RoomState
				if json.Unmarshal(env.Payload, &st) == nil && onState != nil {
					onState(st)
				}
			case "stage.feedback":
				var fb FeedbackEvent
				if json.Unmarshal(env.Payload, &fb) == nil && onFeedback != nil {
					onFeedback(fb)
				}
			case "room.peers":
				var pr RoomPeers
				if json.Unmarshal(env.Payload, &pr) == nil && onPeers != nil {
					onPeers(pr)
				}
			}
		}
	}()
	return nil
}

func (c *CompanionClient) Send(eventType string, payload interface{}) error {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("not connected")
	}
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return conn.WriteJSON(Envelope{
		Type:    eventType,
		Sender:  "companion",
		Ts:      time.Now().UnixMilli(),
		Payload: rawPayload,
	})
}

func (c *CompanionClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
}
