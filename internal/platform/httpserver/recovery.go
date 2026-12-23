package httpserver

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

type trackingResponseWriter struct {
	http.ResponseWriter
	committed bool
}

func (w *trackingResponseWriter) WriteHeader(statusCode int) {
	if w.committed {
		return
	}

	w.committed = true
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *trackingResponseWriter) Write(data []byte) (int, error) {
	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(data)
}

func (w *trackingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func NewRecoveryMiddleware(logger *slog.Logger) (Middleware, error) {
	if logger == nil {
		return nil, errors.New("recovery logger is required")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			trackedWriter := &trackingResponseWriter{
				ResponseWriter: w,
			}

			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}

				requestID := RequestIDFromContext(r.Context())

				logger.Error(
					"HTTP handler panic recovered",
					"request_id", requestID,
					"panic_type", fmt.Sprintf("%T", recovered),
					"response_committed", trackedWriter.committed,
				)

				// A committed response cannot safely be replaced.
				if trackedWriter.committed {
					return
				}

				// Use the centralized API error formatter.
				if err := WriteError(trackedWriter, r, nil); err != nil {
					logger.Error(
						"Failed to write HTTP recovery response",
						"request_id", requestID,
						"error_type", fmt.Sprintf("%T", err),
					)
				}
			}()

			next.ServeHTTP(trackedWriter, r)
		})
	}, nil
}
