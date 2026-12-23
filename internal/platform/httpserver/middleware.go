package httpserver

import "net/http"

// Middleware represents an HTTP middleware component.
type Middleware func(http.Handler) http.Handler
