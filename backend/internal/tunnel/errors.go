package tunnel

import "net/http"

// Error carries an HTTP status code for tunnel domain errors.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

func errInvalid(msg string) error  { return &Error{Status: http.StatusBadRequest, Message: msg} }
func errNotFound(msg string) error { return &Error{Status: http.StatusNotFound, Message: msg} }
func errConflict(msg string) error { return &Error{Status: http.StatusConflict, Message: msg} }
func errUpstream(msg string) error { return &Error{Status: http.StatusBadGateway, Message: msg} }
