package api

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type WSMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type wsConn struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

type WSHub struct {
	mu      sync.RWMutex
	clients map[*wsConn]bool
}

func NewWSHub() *WSHub {
	return &WSHub{clients: make(map[*wsConn]bool)}
}

func (h *WSHub) Add(conn *websocket.Conn) *wsConn {
	wc := &wsConn{conn: conn}
	h.mu.Lock()
	h.clients[wc] = true
	h.mu.Unlock()
	return wc
}

func (h *WSHub) Remove(wc *wsConn) {
	h.mu.Lock()
	delete(h.clients, wc)
	h.mu.Unlock()
	wc.conn.Close()
}

func (h *WSHub) Broadcast(msg WSMessage) {
	data, _ := json.Marshal(msg)
	h.mu.RLock()
	var failed []*wsConn
	for wc := range h.clients {
		wc.mu.Lock()
		err := wc.conn.WriteMessage(websocket.TextMessage, data)
		wc.mu.Unlock()
		if err != nil {
			failed = append(failed, wc)
		}
	}
	h.mu.RUnlock()
	for _, wc := range failed {
		h.Remove(wc)
	}
}

func (s *Server) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade: %v", err)
		return
	}
	wc := s.hub.Add(conn)
	defer s.hub.Remove(wc)

	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}
}
