package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

// writeJSON writes v as JSON with status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// apiError is the error shape of NestJS, which the surface of Stockkarte
// expects.
type apiError struct {
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
	Error      string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, apiError{StatusCode: status, Message: message, Error: http.StatusText(status)})
}

// badRequest is a validation error; its text goes to the caller.
type badRequest string

func (e badRequest) Error() string { return string(e) }

func isJSON(r *http.Request) bool {
	t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && t == "application/json"
}

// decode reads exactly one JSON value into v. Unknown fields are an
// error, at every depth.
func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return decodeError(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return badRequest("body must hold a single JSON value")
	}
	return nil
}

// decodeOptional is decode for a body that may be empty: false without a
// body.
func decodeOptional(r *http.Request, v any) (bool, error) {
	body := bufio.NewReader(r.Body)
	if _, err := body.Peek(1); errors.Is(err, io.EOF) {
		return false, nil
	}
	r.Body = struct {
		io.Reader
		io.Closer
	}{body, r.Body}
	return true, decode(r, v)
}

func decodeError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return err
	}
	var bad badRequest
	if errors.As(err, &bad) {
		return bad
	}
	// The messages of encoding/json name fields and types, not values.
	return badRequest("invalid JSON: " + err.Error())
}

// opt is a field of a request or an answer that may be missing, null or
// set.
type opt[T any] struct {
	Set  bool // the field is present, maybe null
	Null bool
	V    T
}

func (o *opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(&o.V)
}

// IsZero makes a missing field stay missing in an answer (omitzero).
func (o opt[T]) IsZero() bool { return !o.Set }

func (o opt[T]) MarshalJSON() ([]byte, error) {
	if o.Null {
		return []byte("null"), nil
	}
	return json.Marshal(o.V)
}

// value returns the value of a field that must not be null.
func (o opt[T]) value(field string) (T, error) {
	if o.Null {
		var zero T
		return zero, badRequest(field + " must not be null")
	}
	return o.V, nil
}
