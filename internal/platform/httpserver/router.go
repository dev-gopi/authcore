package httpserver

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// Route describes one HTTP endpoint.
//
// Middleware is applied in declaration order: the first middleware
// becomes the outermost middleware.
type Route struct {
	Method     string
	Pattern    string
	Handler    http.Handler
	Middleware []Middleware
}

// Router registers HTTP routes and delegates request matching to
// Go's standard-library ServeMux.
type Router struct {
	mu         sync.Mutex
	mux        *http.ServeMux
	registered map[string]struct{}
}

// NewRouter creates a router and registers the supplied routes.
func NewRouter(routes ...Route) (*Router, error) {
	router := &Router{
		mux:        http.NewServeMux(),
		registered: make(map[string]struct{}),
	}

	for _, route := range routes {
		if err := router.Handle(route); err != nil {
			return nil, err
		}
	}

	return router, nil
}

// Handle registers one method-specific route.
func (r *Router) Handle(route Route) error {
	if r == nil || r.mux == nil {
		return errors.New("HTTP router is not initialized")
	}

	if !validHTTPMethod(route.Method) {
		return fmt.Errorf("invalid HTTP method %q", route.Method)
	}

	if route.Pattern == "" || !strings.HasPrefix(route.Pattern, "/") {
		return errors.New("route pattern must begin with /")
	}

	if strings.ContainsAny(route.Pattern, "?#") {
		return errors.New("route pattern must not contain a query or fragment")
	}

	if route.Handler == nil {
		return errors.New("route handler is required")
	}

	handler := route.Handler

	for i := len(route.Middleware) - 1; i >= 0; i-- {
		middleware := route.Middleware[i]
		if middleware == nil {
			return errors.New("route middleware cannot be nil")
		}

		handler = middleware(handler)
		if handler == nil {
			return errors.New("route middleware returned a nil handler")
		}
	}

	pattern := route.Method + " " + route.Pattern

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.registered[pattern]; exists {
		return fmt.Errorf("route %q is already registered", pattern)
	}

	if err := registerServeMuxPattern(r.mux, pattern, handler); err != nil {
		return err
	}

	r.registered[pattern] = struct{}{}

	return nil
}

// ServeHTTP implements http.Handler.
func (r *Router) ServeHTTP(
	w http.ResponseWriter,
	request *http.Request,
) {
	if r == nil || r.mux == nil {
		WriteError(w, request, errors.New("HTTP router is not initialized"))
		return
	}

	r.mux.ServeHTTP(w, request)
}

// registerServeMuxPattern converts ServeMux registration panics into errors.
// This allows invalid or conflicting route definitions to fail during
// application initialization rather than crashing unexpectedly.
func registerServeMuxPattern(
	mux *http.ServeMux,
	pattern string,
	handler http.Handler,
) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf(
				"register route %q: %v",
				pattern,
				recovered,
			)
		}
	}()

	mux.Handle(pattern, handler)

	return nil
}
