package httpserver

import (
	"mime"
	"net/http"
	"strings"
)

// NewJSONContentTypeMiddleware validates JSON media types.
//
// Attach this middleware only to endpoints that require JSON request bodies.
// It accepts application/json and application/*+json.
func NewJSONContentTypeMiddleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			values := r.Header.Values("Content-Type")

			if len(values) != 1 {
				writeUnsupportedMediaType(w, r)
				return
			}

			mediaType, parameters, err := mime.ParseMediaType(values[0])
			if err != nil {
				writeUnsupportedMediaType(w, r)
				return
			}

			parts := strings.Split(mediaType, "/")

			if len(parts) != 2 ||
				parts[0] != "application" ||
				!(parts[1] == "json" || strings.HasSuffix(parts[1], "+json")) {
				writeUnsupportedMediaType(w, r)
				return
			}

			// Only UTF-8 JSON is accepted.
			if charset, exists := parameters["charset"]; exists &&
				!strings.EqualFold(charset, "utf-8") {
				writeUnsupportedMediaType(w, r)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func writeUnsupportedMediaType(
	w http.ResponseWriter,
	r *http.Request,
) {
	apiError, _ := NewPublicError(
		http.StatusUnsupportedMediaType,
		"unsupported_media_type",
		"This endpoint requires a supported JSON Content-Type.",
	)

	_ = WriteError(w, r, apiError)
}
