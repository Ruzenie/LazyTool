package httpapi

import (
	"log"
	"net/http"

	"github.com/gorilla/websocket"
)

type WebSocketBackend interface {
	RegisterWebSocket(*websocket.Conn) func()
}

var websocketUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func WebSocketHandler(backend WebSocketBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocketUpgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("ws upgrade: %v", err)
			return
		}
		remove := backend.RegisterWebSocket(conn)
		defer remove()

		for {
			_, _, err := conn.ReadMessage()
			if err != nil {
				break
			}
		}
	}
}
