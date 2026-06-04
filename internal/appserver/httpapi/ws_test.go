package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type fakeWebSocketBackend struct {
	registered chan struct{}
	removed    chan struct{}
}

func (b *fakeWebSocketBackend) RegisterWebSocket(*websocket.Conn) func() {
	close(b.registered)
	return func() {
		close(b.removed)
	}
}

func TestWebSocketHandlerRegistersConnection(t *testing.T) {
	backend := &fakeWebSocketBackend{registered: make(chan struct{}), removed: make(chan struct{})}
	server := httptest.NewServer(WebSocketHandler(backend))
	defer server.Close()

	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	select {
	case <-backend.registered:
	case <-time.After(time.Second):
		t.Fatal("websocket was not registered")
	}

	_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "done"))
	select {
	case <-backend.removed:
	case <-time.After(time.Second):
		t.Fatal("websocket cleanup was not called")
	}
}
