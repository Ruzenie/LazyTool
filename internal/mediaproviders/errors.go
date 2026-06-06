package mediaproviders

type ErrorCode string

const (
	ErrUnsupportedKind     ErrorCode = "unsupported_kind"
	ErrUnsupportedProtocol ErrorCode = "unsupported_protocol"
	ErrInvalidRequest      ErrorCode = "invalid_request"
	ErrProviderFailed      ErrorCode = "provider_failed"
	ErrTaskNotFound        ErrorCode = "task_not_found"
	ErrStoreFailed         ErrorCode = "store_failed"
)

type Error struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message,omitempty"`
}

func (e Error) Error() string {
	if e.Message == "" {
		return string(e.Code)
	}
	return string(e.Code) + ": " + e.Message
}
