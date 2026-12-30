// Package apperr istemciye dönebilen sabit hata kodlarını tutar.
package apperr

type Error struct {
	Status int
	Code   string
}

func New(status int, code string) *Error { return &Error{status, code} }

func (e *Error) Error() string { return e.Code }

var (
	Invalid              = New(400, "invalid_request")
	AssistantUnavailable = New(503, "assistant_unavailable")
	AssistantBusy        = New(429, "assistant_busy")
	AssistantInvalid     = New(502, "assistant_invalid")
)
