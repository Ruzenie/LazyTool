package api

import "github.com/ruzenie/lazy-tool/internal/automation"

// BroadcastUIAction pushes a UI action to the connected macOS app so it can
// perform the actual SwiftUI side effect.
func (s *Server) BroadcastUIAction(result automation.UIActionResult) {
	if s == nil || s.hub == nil {
		return
	}
	s.hub.Broadcast(WSMessage{Type: "ui.action", Data: result})
}
