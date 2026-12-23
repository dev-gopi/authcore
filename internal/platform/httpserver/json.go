package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
)

// WriteJSON writes a consistent JSON response.
//
// The response is encoded before headers are written, so encoding failures
// do not leave a partially committed HTTP response.
func WriteJSON(
	w http.ResponseWriter,
	statusCode int,
	value any,
) error {
	if w == nil {
		return errors.New("JSON response writer is required")
	}

	if statusCode < 200 ||
		statusCode >= 300 ||
		statusCode == http.StatusNoContent ||
		statusCode == http.StatusResetContent {
		return errors.New("JSON response status must be a body-bearing 2xx status")
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode JSON response: %w", err)
	}

	encoded = append(encoded, '\n')

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(statusCode)

	if _, err := w.Write(encoded); err != nil {
		return fmt.Errorf("write JSON response: %w", err)
	}

	return nil
}

// DecodeJSON decodes exactly one JSON value from the request body.
//
// Unknown object fields are rejected. Request-body size enforcement remains
// the responsibility of the configured HTTP request-body limit middleware.
func DecodeJSON(
	r *http.Request,
	destination any,
) error {
	if r == nil {
		return errors.New("JSON request is required")
	}

	if r.Body == nil {
		return newJSONRequestError(
			"request_body_required",
			"A JSON request body is required.",
		)
	}

	if destination == nil {
		return errors.New("JSON decode destination is required")
	}

	target := reflect.ValueOf(destination)

	if target.Kind() != reflect.Pointer || target.IsNil() {
		return errors.New("JSON decode destination must be a non-nil pointer")
	}

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		if errors.Is(err, io.EOF) {
			return newJSONRequestError(
				"request_body_required",
				"A JSON request body is required.",
			)
		}

		return classifyJSONDecodeError(err)
	}

	// Reject a second JSON value or any invalid trailing content.
	var trailing json.RawMessage

	err := decoder.Decode(&trailing)

	switch {
	case errors.Is(err, io.EOF):
		return nil

	case err == nil:
		return newJSONRequestError(
			"multiple_json_values",
			"Request body must contain exactly one JSON value.",
		)

	default:
		return classifyJSONDecodeError(err)
	}
}

func classifyJSONDecodeError(err error) error {
	var bodyLimitError *http.MaxBytesError

	if errors.As(err, &bodyLimitError) {
		return err
	}

	if errors.Is(err, io.ErrUnexpectedEOF) {
		return newJSONRequestError(
			"invalid_json",
			"Request body must contain valid JSON.",
		)
	}

	var syntaxError *json.SyntaxError

	if errors.As(err, &syntaxError) {
		return newJSONRequestError(
			"invalid_json",
			"Request body must contain valid JSON.",
		)
	}

	var typeError *json.UnmarshalTypeError

	if errors.As(err, &typeError) {
		return newJSONRequestError(
			"invalid_request_body",
			"Request body does not match the expected JSON structure.",
		)
	}

	return newJSONRequestError(
		"invalid_request_body",
		"Request body does not match the expected JSON structure.",
	)
}

func newJSONRequestError(code, message string) error {
	apiError, err := NewPublicError(
		http.StatusBadRequest,
		code,
		message,
	)
	if err != nil {
		return fmt.Errorf("create JSON request error: %w", err)
	}

	return apiError
}
