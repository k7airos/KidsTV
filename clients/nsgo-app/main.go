package main

import (
	"fmt"
	"os"
	"sync"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	storageServerKey = "kidstv_server_url"
	storageRoomKey   = "kidstv_room_code"
)

func main() {
	nsgo.Run(Root, nsgo.WindowSize(480, 760))
}

func Root(cx *core.Scope) core.Node {
	storage := cx.Storage()

	defaultServer := os.Getenv("KIDSTV_SERVER_URL")
	if defaultServer == "" {
		if saved, ok := storage.GetItem(storageServerKey); ok && saved != "" {
			defaultServer = saved
		} else {
			defaultServer = "http://127.0.0.1:8097"
		}
	}
	defaultRoom := os.Getenv("KIDSTV_ROOM")
	if defaultRoom == "" {
		if saved, ok := storage.GetItem(storageRoomKey); ok && saved != "" {
			defaultRoom = saved
		} else {
			defaultRoom = "1001"
		}
	}

	statusSig := core.NewSignal(cx, "Disconnected · Tap Connect")
	phaseSig := core.NewSignal(cx, "browsing")
	lessonSig := core.NewSignal(cx, "Waiting for TV lesson...")
	feedbackSig := core.NewSignal(cx, "Ready to pair with room "+defaultRoom)
	starsSig := core.NewSignal(cx, 0)

	var mu sync.Mutex
	var client *CompanionClient
	var latestState RoomState

	connect := func() {
		statusSig.Set("Connecting to " + defaultServer + "...")
		go func() {
			cli := NewCompanionClient(defaultServer, defaultRoom)
			health, err := cli.CheckHealth()
			if err != nil {
				cx.Post(func() { statusSig.Set("Unreachable: " + err.Error()) })
				return
			}
			err = cli.Connect(
				func(st RoomState) {
					mu.Lock()
					latestState = st
					mu.Unlock()
					cx.Post(func() {
						phaseSig.Set(st.Phase)
						if st.LessonTitle != "" {
							lessonSig.Set(fmt.Sprintf("%s (%s · #%d)", st.LessonTitle, st.ActivityType, st.ActivityIndex+1))
						}
						starsSig.Set(st.StarsEarned)
					})
				},
				func(fb FeedbackEvent) {
					cx.Post(func() {
						feedbackSig.Set(fmt.Sprintf("[%s] %s", fb.Kind, fb.Message))
					})
				},
				func(pr RoomPeers) {
					cx.Post(func() {
						statusSig.Set(fmt.Sprintf("Room %s · TV:%d Companion:%d", pr.Code, pr.TVCount, pr.CompanionCount))
					})
				},
				func(err error) {
					cx.Post(func() { statusSig.Set("Disconnected: " + err.Error()) })
				},
			)
			if err != nil {
				cx.Post(func() { statusSig.Set("WS Error: " + err.Error()) })
				return
			}
			mu.Lock()
			if client != nil {
				client.Close()
			}
			client = cli
			mu.Unlock()
			cx.Post(func() {
				statusSig.Set("Connected · " + health)
			})
		}()
	}

	sendEvent := func(evType string, payload map[string]interface{}) {
		mu.Lock()
		cli := client
		mu.Unlock()
		if cli == nil {
			feedbackSig.Set("Connect to KidsTV server first.")
			return
		}
		if err := cli.Send(evType, payload); err != nil {
			feedbackSig.Set("Send error: " + err.Error())
		}
	}

	return core.Box("gap-4 p-6",
		core.Text{Class: "text-2xl font-bold", Content: "KidsTV Companion (NSGo)"},
		core.Text{Class: "text-sm", Content: fmt.Sprintf("Server: %s  |  Room: %s", defaultServer, defaultRoom)},
		core.Text{Class: "text-base font-semibold", ContentFunc: statusSig.Get},
		core.Text{Class: "text-lg", ContentFunc: func() string {
			return fmt.Sprintf("Stage: %s  |  Stars: %d", phaseSig.Get(), starsSig.Get())
		}},
		core.Text{Class: "text-base", ContentFunc: lessonSig.Get},
		core.Text{Class: "text-sm", ContentFunc: feedbackSig.Get},

		ui.Button{Text: "Connect to TV Room", OnPress: connect},
		ui.Button{Text: "Start Episode 1 / Play", OnPress: func() {
			sendEvent("player.control", map[string]interface{}{"action": "select_episode", "index": 0})
		}},
		ui.Button{Text: "Skip Video -> Interactive Stage", OnPress: func() {
			sendEvent("player.control", map[string]interface{}{"action": "skip_to_activity"})
		}},
		ui.Button{Text: "Speak Complete (Mic / Tap)", OnPress: func() {
			mu.Lock()
			aid := latestState.ActivityID
			mu.Unlock()
			sendEvent("activity.speak_detected", map[string]interface{}{
				"activity_id": aid,
				"level":       0.95,
				"source":      "nsgo_button",
			})
		}},
		ui.Button{Text: "Book Next Page", OnPress: func() {
			mu.Lock()
			nextPage := latestState.BookPage + 1
			mu.Unlock()
			sendEvent("book.turn_page", map[string]interface{}{"page_index": nextPage})
		}},
		ui.Button{Text: "Return to Lobby", OnPress: func() {
			sendEvent("player.control", map[string]interface{}{"action": "exit"})
		}},
	)
}
