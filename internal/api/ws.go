package api

import (
	"encoding/json"
	"sync"

	"github.com/gorilla/websocket"
)

type WSMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// sendBuffer bounds how many pending messages a slow client may queue before
// the hub starts dropping output deltas for that client. Status-change events
// always carry a full snapshot, so a client that drops deltas still converges
// on the next snapshot or REST refresh.
const sendBuffer = 256

type wsConn struct {
	conn   *websocket.Conn
	send   chan []byte
	closed chan struct{}
	once   sync.Once
}

type WSHub struct {
	mu               sync.RWMutex
	clients          map[*wsConn]bool
	eventSubscribers map[chan []byte]bool
}

func NewWSHub() *WSHub {
	return &WSHub{
		clients:          make(map[*wsConn]bool),
		eventSubscribers: make(map[chan []byte]bool),
	}
}

func (h *WSHub) SubscribeEvents() (<-chan []byte, func()) {
	ch := make(chan []byte, sendBuffer)
	h.mu.Lock()
	h.eventSubscribers[ch] = true
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.eventSubscribers, ch)
		close(ch)
		h.mu.Unlock()
	}
}

func (h *WSHub) Add(conn *websocket.Conn) *wsConn {
	wc := &wsConn{
		conn:   conn,
		send:   make(chan []byte, sendBuffer),
		closed: make(chan struct{}),
	}
	h.mu.Lock()
	h.clients[wc] = true
	h.mu.Unlock()
	go h.writeLoop(wc)
	return wc
}

func (h *WSHub) Remove(wc *wsConn) {
	h.mu.Lock()
	delete(h.clients, wc)
	h.mu.Unlock()
	wc.once.Do(func() {
		close(wc.closed)
		wc.conn.Close()
	})
}

// writeLoop is the only goroutine that writes to a given connection, so no
// per-write mutex is needed. A slow or stuck client is bounded by sendBuffer.
func (h *WSHub) writeLoop(wc *wsConn) {
	for {
		select {
		case <-wc.closed:
			return
		case data := <-wc.send:
			if err := wc.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				h.Remove(wc)
				return
			}
		}
	}
}

func (h *WSHub) Broadcast(msg WSMessage) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	for wc := range h.clients {
		select {
		case wc.send <- data:
		default:
			// Client cannot keep up; drop this message rather than blocking the
			// PTY reader or other clients. Convergence is restored by the next
			// full snapshot event.
		}
	}
	for ch := range h.eventSubscribers {
		select {
		case ch <- data:
		default:
		}
	}
	h.mu.RUnlock()
}

func (s *Server) SubscribeEvents() (<-chan []byte, func()) {
	if s.hub == nil {
		s.hub = NewWSHub()
	}
	return s.hub.SubscribeEvents()
}

func (s *Server) RegisterWebSocket(conn *websocket.Conn) func() {
	if s.hub == nil {
		s.hub = NewWSHub()
	}
	wc := s.hub.Add(conn)
	return func() {
		s.hub.Remove(wc)
	}
}
