package hermes

import "context"

type Message struct {
	Recipient string `json:"recipient"`
	Body      string `json:"body"`
}

type UploadLink struct {
	URL   string `json:"url"`
	Token string `json:"token,omitempty"`
}

type Client interface {
	SendMessage(ctx context.Context, message Message) error
	CreateUploadLink(ctx context.Context, sender string) (UploadLink, error)
	SubmitCommand(ctx context.Context, sender string, command string) (string, error)
	GetHelp(ctx context.Context, sender string) (string, error)
}
