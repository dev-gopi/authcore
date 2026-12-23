package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouterRegistersAndDispatchesRoute(t *testing.T) {
	router, err := NewRouter(Route{
		Method:  http.MethodGet,
		Pattern: "/api/v1/status",
		Handler: http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("running"))
		}),
	})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/status",
		nil,
	)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	if response.Body.String() != "running" {
		t.Fatalf("body = %q, want running", response.Body.String())
	}
}

func TestRouterAppliesRouteMiddleware(t *testing.T) {
	middleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.Header().Set("X-Route-Test", "applied")
			next.ServeHTTP(w, r)
		})
	}

	router, err := NewRouter(Route{
		Method:  http.MethodGet,
		Pattern: "/api/v1/test",
		Handler: http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.WriteHeader(http.StatusOK)
		}),
		Middleware: []Middleware{middleware},
	})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Header().Get("X-Route-Test") != "applied" {
		t.Fatal("route middleware was not applied")
	}
}

func TestRouterRejectsInvalidRoutes(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		pattern string
	}{
		{
			name:    "empty method",
			method:  "",
			pattern: "/api/test",
		},
		{
			name:    "lowercase method",
			method:  "get",
			pattern: "/api/test",
		},
		{
			name:    "empty pattern",
			method:  http.MethodGet,
			pattern: "",
		},
		{
			name:    "relative pattern",
			method:  http.MethodGet,
			pattern: "api/test",
		},
		{
			name:    "query in pattern",
			method:  http.MethodGet,
			pattern: "/api/test?active=true",
		},
		{
			name:    "invalid ServeMux pattern",
			method:  http.MethodGet,
			pattern: "/users/{id",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router, err := NewRouter(Route{
				Method:  test.method,
				Pattern: test.pattern,
				Handler: http.NotFoundHandler(),
			})

			if err == nil {
				t.Fatal("expected route registration error")
			}

			if router != nil {
				t.Fatal("expected nil router after failed initialization")
			}
		})
	}
}

func TestRouterRejectsNilHandler(t *testing.T) {
	_, err := NewRouter(Route{
		Method:  http.MethodGet,
		Pattern: "/api/test",
		Handler: nil,
	})

	if err == nil {
		t.Fatal("expected error for nil handler")
	}
}

func TestRouterRejectsNilMiddleware(t *testing.T) {
	_, err := NewRouter(Route{
		Method:  http.MethodGet,
		Pattern: "/api/test",
		Handler: http.NotFoundHandler(),
		Middleware: []Middleware{
			nil,
		},
	})

	if err == nil {
		t.Fatal("expected error for nil middleware")
	}
}

func TestRouterRejectsDuplicateRoutes(t *testing.T) {
	route := Route{
		Method:  http.MethodGet,
		Pattern: "/api/test",
		Handler: http.NotFoundHandler(),
	}

	_, err := NewRouter(route, route)

	if err == nil {
		t.Fatal("expected duplicate route error")
	}
}

func TestRouterRejectsConflictingPatterns(t *testing.T) {
	routes := []Route{
		{
			Method:  http.MethodGet,
			Pattern: "/users/{id}",
			Handler: http.NotFoundHandler(),
		},
		{
			Method:  http.MethodGet,
			Pattern: "/users/{name}",
			Handler: http.NotFoundHandler(),
		},
	}

	_, err := NewRouter(routes...)

	if err == nil {
		t.Fatal("expected conflicting route error")
	}
}

func TestRouterReturnsMethodNotAllowed(t *testing.T) {
	router, err := NewRouter(Route{
		Method:  http.MethodGet,
		Pattern: "/api/test",
		Handler: http.NotFoundHandler(),
	})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/test", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"status = %d, want %d",
			response.Code,
			http.StatusMethodNotAllowed,
		)
	}

	if !strings.Contains(response.Header().Get("Allow"), http.MethodGet) {
		t.Fatalf("Allow header does not contain GET: %q", response.Header().Get("Allow"))
	}
}

func TestRouterReturnsNotFoundForUnknownPath(t *testing.T) {
	router, err := NewRouter(Route{
		Method:  http.MethodGet,
		Pattern: "/api/test",
		Handler: http.NotFoundHandler(),
	})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}
