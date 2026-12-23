package ratelimit

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

// JSONIdentifierMiddleware extracts a top-level JSON string field for
// pre-authentication limits such as login, OTP and account recovery. The body
// is restored so the controller can decode it normally. Malformed JSON is not
// rejected here; the controller remains responsible for request validation.
func JSONIdentifierMiddleware(
	dimension Dimension,
	field string,
	maxBytes int64,
) (httpserver.Middleware, error) {
	if dimension != DimensionIdentity {
		return nil, errors.New("JSON identifier middleware supports only the identity dimension")
	}
	if field == "" || len(field) > 64 || strings.TrimSpace(field) != field {
		return nil, errors.New("JSON identifier field name is invalid")
	}
	if maxBytes < 1 || maxBytes > 1<<20 {
		return nil, errors.New("JSON identifier body limit must be between 1 byte and 1 MiB")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil {
				next.ServeHTTP(w, r)
				return
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
			_ = r.Body.Close()
			if err != nil {
				_ = httpserver.WriteError(w, r, err)
				return
			}
			if int64(len(body)) > maxBytes {
				_ = httpserver.WriteError(w, r, &http.MaxBytesError{Limit: maxBytes})
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			var payload map[string]json.RawMessage
			if err := json.Unmarshal(body, &payload); err == nil {
				var value string
				if raw, exists := payload[field]; exists && json.Unmarshal(raw, &value) == nil {
					value = NormalizeIdentifier(value)
					if value != "" && len(value) <= 512 {
						r = r.WithContext(WithDimension(r.Context(), dimension, value))
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}
