package httpapi

import (
	"net/http"
)

type EventStreamBackend interface {
	SubscribeEvents() (<-chan []byte, func())
}

func EventStreamHandler(backend EventStreamBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		events, unsubscribe := backend.SubscribeEvents()
		defer unsubscribe()

		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-store")
		flusher, _ := w.(http.Flusher)

		for {
			select {
			case <-r.Context().Done():
				return
			case data, ok := <-events:
				if !ok {
					return
				}
				if _, err := w.Write(append(data, '\n')); err != nil {
					return
				}
				if flusher != nil {
					flusher.Flush()
				}
			}
		}
	}
}
