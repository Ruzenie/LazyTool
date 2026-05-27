package notify

import "context"

type Notifier interface {
	Name() string
	Send(ctx context.Context, msg Message) error
}

type Message struct {
	Title   string
	Body    string
	Channel string
}
