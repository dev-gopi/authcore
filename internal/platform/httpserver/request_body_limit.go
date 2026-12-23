package httpserver

import (
	"errors"
	"net/http"
)

const maximumAllowedRequestBodyBytes int64 = 10 * 1024 * 1024

func NewRequestBodyLimitMiddleware(
	maxBytes int64,
) (Middleware, error) {
	if maxBytes < 1 || maxBytes > maximumAllowedRequestBodyBytes {
		return nil, errors.New("request body limit must be between 1 byte and 10 MiB")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Reject requests whose declared size is already too large.
			if r.ContentLength > maxBytes {
				err, _ := NewPublicError(
					http.StatusRequestEntityTooLarge,
					"request_body_too_large",
					"Request body exceeds the allowed size.",
				)

				_ = WriteError(w, r, err)
				return
			}

			// Also limit bodies where Content-Length is unknown,
			// such as chunked transfer encoding.
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}

			next.ServeHTTP(w, r)
		})
	}, nil
}
