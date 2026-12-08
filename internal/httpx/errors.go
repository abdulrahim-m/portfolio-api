// Package httpx contains the small HTTP toolkit the API is built on: one error
// type with one JSON shape, JSON encode/decode helpers, pagination, and the
// request-scoped context values (request id, client IP, admin flag).
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// FieldError describes one invalid input field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error is the only error shape the API ever returns:
//
//	{"error": {"code": "...", "message": "...", "details": [...], "request_id": "..."}}
type Error struct {
	Status  int
	Code    string
	Message string
	Details []FieldError
	Headers http.Header
	Err     error // internal cause; logged, never sent to the client
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func (e *Error) Unwrap() error { return e.Err }

func newError(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

func (e *Error) withHeader(k, v string) *Error {
	if e.Headers == nil {
		e.Headers = http.Header{}
	}
	e.Headers.Set(k, v)
	return e
}

func BadRequest(msg string) *Error { return newError(http.StatusBadRequest, "bad_request", msg) }

func Unauthorized(msg string) *Error {
	return newError(http.StatusUnauthorized, "unauthorized", msg).
		withHeader("WWW-Authenticate", `Bearer realm="portfolio-api"`)
}

func InvalidCredentials() *Error {
	e := newError(http.StatusUnauthorized, "invalid_credentials", "incorrect password")
	return e
}

func NotFound(what string) *Error {
	return newError(http.StatusNotFound, "not_found", what+" not found")
}

func MethodNotAllowed(allow []string) *Error {
	return newError(http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed for this path").
		withHeader("Allow", strings.Join(allow, ", "))
}

func Conflict(msg string) *Error { return newError(http.StatusConflict, "conflict", msg) }

func PayloadTooLarge() *Error {
	return newError(http.StatusRequestEntityTooLarge, "payload_too_large", "request body is too large")
}

func UnsupportedMediaType() *Error {
	return newError(http.StatusUnsupportedMediaType, "unsupported_media_type",
		"Content-Type must be application/json")
}

func Validation(details []FieldError) *Error {
	e := newError(http.StatusUnprocessableEntity, "validation_failed", "one or more fields are invalid")
	e.Details = details
	return e
}

func TooManyRequests(retryAfter time.Duration) *Error {
	secs := int(retryAfter.Seconds()) + 1
	return newError(http.StatusTooManyRequests, "rate_limited", "too many requests, slow down").
		withHeader("Retry-After", strconv.Itoa(secs))
}

// Unavailable is returned when a dependency (the database) is down.
func Unavailable(err error) *Error {
	e := newError(http.StatusServiceUnavailable, "unavailable", "service temporarily unavailable")
	e.Err = err
	return e
}

// Internal wraps an unexpected failure. The client only ever sees a generic message.
func Internal(err error) *Error {
	e := newError(http.StatusInternalServerError, "internal_error", "something went wrong on our side")
	e.Err = err
	return e
}

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code      string       `json:"code"`
	Message   string       `json:"message"`
	Details   []FieldError `json:"details,omitempty"`
	RequestID string       `json:"request_id,omitempty"`
}

// WriteError renders any error as the standard JSON envelope. Non-*Error values
// are treated as internal errors: logged in full, reported generically.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var he *Error
	if !errors.As(err, &he) {
		he = Internal(err)
	}
	rid := RequestID(r.Context())
	if he.Status >= 500 {
		cause := he.Err
		if cause == nil {
			cause = he
		}
		slog.Error("request failed", "request_id", rid, "method", r.Method, "path", r.URL.Path, "error", cause)
	}
	for k, v := range he.Headers {
		w.Header()[k] = v
	}
	body, _ := json.Marshal(errorBody{Error: errorPayload{
		Code: he.Code, Message: he.Message, Details: he.Details, RequestID: rid,
	}})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(he.Status)
	_, _ = w.Write(append(body, '\n'))
}

// HandlerFunc is an http.Handler that may return an error; the error is
// rendered consistently by WriteError.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func (f HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f(w, r); err != nil {
		WriteError(w, r, err)
	}
}
