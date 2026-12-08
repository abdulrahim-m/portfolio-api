package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

// JSON writes v as a JSON response with the given status.
func JSON(w http.ResponseWriter, status int, v any) error {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		return Internal(err)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
	return nil
}

func NoContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Meta accompanies every list response.
type Meta struct {
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// List is the envelope for every collection endpoint.
type List[T any] struct {
	Data []T  `json:"data"`
	Meta Meta `json:"meta"`
}

// NewList builds a List for an unpaginated collection.
func NewList[T any](items []T) List[T] {
	return List[T]{Data: items, Meta: Meta{Total: len(items), Limit: len(items)}}
}

// DecodeJSON parses a single JSON object from the request body into dst.
// Unknown fields, trailing data and wrong types are rejected with clear errors.
func DecodeJSON(r *http.Request, dst any) error {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		return UnsupportedMediaType()
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var (
			syn *json.SyntaxError
			ute *json.UnmarshalTypeError
			mbe *http.MaxBytesError
		)
		switch {
		case errors.As(err, &mbe):
			return PayloadTooLarge()
		case errors.Is(err, io.EOF):
			return BadRequest("request body is empty")
		case errors.As(err, &syn), errors.Is(err, io.ErrUnexpectedEOF):
			return BadRequest("request body is not valid JSON")
		case errors.As(err, &ute):
			field := ute.Field
			if field == "" {
				field = "body"
			}
			return Validation([]FieldError{{Field: field,
				Message: "expected " + ute.Type.String() + ", got " + ute.Value}})
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			name := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
			return Validation([]FieldError{{Field: name, Message: "unknown field"}})
		default:
			return BadRequest("request body could not be parsed")
		}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return BadRequest("request body must contain a single JSON object")
	}
	return nil
}

// Page holds validated pagination parameters.
type Page struct{ Limit, Offset int }

// ParsePage reads ?limit= and ?offset=, applying the default and cap.
func ParsePage(r *http.Request, defLimit, maxLimit int) (Page, error) {
	p := Page{Limit: defLimit}
	var errs []FieldError
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			errs = append(errs, FieldError{"limit", "must be an integer between 1 and " + strconv.Itoa(maxLimit)})
		} else {
			p.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			errs = append(errs, FieldError{"offset", "must be a non-negative integer"})
		} else {
			p.Offset = n
		}
	}
	if len(errs) > 0 {
		return p, Validation(errs)
	}
	return p, nil
}

// Validator accumulates field errors so a request reports all its problems at once.
type Validator struct{ errs []FieldError }

func (v *Validator) Add(field, msg string) { v.errs = append(v.errs, FieldError{field, msg}) }

func (v *Validator) Check(ok bool, field, msg string) {
	if !ok {
		v.Add(field, msg)
	}
}

// Err returns nil when valid, otherwise a 422 validation error.
func (v *Validator) Err() error {
	if len(v.errs) == 0 {
		return nil
	}
	return Validation(v.errs)
}
