package httpserver

import (
	"errors"
	"log/slog"
	"net/http"
	"time"
)

func NewRequestLoggingMiddleware(
	logger *slog.Logger,
) (Middleware, error) {
	if logger == nil {
		return nil, errors.New("request logger is required")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			startedAt := time.Now()

			writer := &observedResponseWriter{
				ResponseWriter: w,
			}

			defer func() {
				status := writer.statusCode
				if !writer.committed {
					status = http.StatusOK
				}

				route := r.Pattern
				if route == "" {
					route = "<unmatched>"
				}

				logger.Info(
					"HTTP request completed",
					"request_id", RequestIDFromContext(r.Context()),
					"method", r.Method,
					"route", route,
					"status", status,
					"duration_ms",
					float64(time.Since(startedAt).Nanoseconds())/
						float64(time.Millisecond),
					"response_bytes", writer.bytesWritten,
				)
			}()

			next.ServeHTTP(writer, r)
		})
	}, nil
}

type observedResponseWriter struct {
	http.ResponseWriter

	statusCode   int
	bytesWritten int64
	committed    bool
}

func (w *observedResponseWriter) WriteHeader(statusCode int) {
	if w.committed {
		return
	}

	w.committed = true
	w.statusCode = statusCode

	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *observedResponseWriter) Write(data []byte) (int, error) {
	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}

	n, err := w.ResponseWriter.Write(data)
	w.bytesWritten += int64(n)

	return n, err
}

// Unwrap enables http.ResponseController to reach the underlying writer.
func (w *observedResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
