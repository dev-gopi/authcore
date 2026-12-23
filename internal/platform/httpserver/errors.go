package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type PublicError struct {
	statusCode int
	code       string
	message    string
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}

// NewPublicError creates a safe client-facing HTTP error.
// Only 4xx errors may be explicitly exposed to clients.
func NewPublicError(
	statusCode int,
	code string,
	message string,
) (*PublicError, error) {
	if statusCode < 400 || statusCode >= 500 {
		return nil, errors.New("public error status must be between 400 and 499")
	}

	if !validErrorCode(code) {
		return nil, errors.New("invalid public error code")
	}

	message = strings.TrimSpace(message)

	if message == "" {
		return nil, errors.New("public error message is required")
	}

	return &PublicError{
		statusCode: statusCode,
		code:       code,
		message:    message,
	}, nil
}

func (e *PublicError) Error() string {
	if e == nil {
		return "public error"
	}

	return e.code
}

func validErrorCode(code string) bool {
	if len(code) == 0 || len(code) > 64 {
		return false
	}

	for i, character := range code {
		valid := character >= 'a' && character <= 'z' ||
			character >= '0' && character <= '9' ||
			character == '_'

		if !valid {
			return false
		}

		if i == 0 && (character < 'a' || character > 'z') {
			return false
		}
	}

	return true
}

// WriteServiceUnavailable writes a generic, safe 503 response for an
// unavailable required infrastructure dependency. It is separate from
// PublicError because PublicError intentionally exposes only 4xx responses.
func WriteServiceUnavailable(
	w http.ResponseWriter,
	r *http.Request,
	code string,
	message string,
) error {
	if w == nil || r == nil {
		return errors.New("service unavailable response requires writer and request")
	}
	if !validErrorCode(code) || strings.TrimSpace(message) == "" {
		return errors.New("service unavailable response details are invalid")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusServiceUnavailable)
	return json.NewEncoder(w).Encode(ErrorResponse{Error: ErrorBody{
		Code: code, Message: message, RequestID: RequestIDFromContext(r.Context()),
	}})
}

// WriteError converts internal errors into a consistent safe API response.
// Unknown errors always become generic HTTP 500 responses.
func WriteError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) error {
	if w == nil {
		return errors.New("error response writer is required")
	}

	if r == nil {
		return errors.New("error response request is required")
	}

	statusCode := http.StatusInternalServerError

	body := ErrorBody{
		Code:      "internal_error",
		Message:   "An unexpected error occurred.",
		RequestID: RequestIDFromContext(r.Context()),
	}

	if err != nil {
		var publicError *PublicError

		if errors.As(err, &publicError) && publicError != nil {
			statusCode = publicError.statusCode
			body.Code = publicError.code
			body.Message = publicError.message
		} else {
			var bodyLimitError *http.MaxBytesError

			if errors.As(err, &bodyLimitError) {
				statusCode = http.StatusRequestEntityTooLarge
				body.Code = "request_body_too_large"
				body.Message = "Request body exceeds the allowed size."
			}
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	w.WriteHeader(statusCode)

	return json.NewEncoder(w).Encode(ErrorResponse{
		Error: body,
	})
}
