package httptransport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

func TestStatusControllerRegistersRootRoute(t *testing.T) {
	controller := NewStatusController()
	routes := controller.Routes()

	if len(routes) != 1 {
		t.Fatalf("route count = %d, want 1", len(routes))
	}

	if routes[0].Method != http.MethodGet {
		t.Fatalf("method = %q, want GET", routes[0].Method)
	}

	if routes[0].Pattern != "/{$}" {
		t.Fatalf("pattern = %q, want /{$}", routes[0].Pattern)
	}

	if routes[0].Handler == nil {
		t.Fatal("route handler is nil")
	}
}

func TestStatusControllerReturnsServiceStatus(t *testing.T) {
	controller := NewStatusController()

	router, err := httpserver.NewRouter(controller.Routes()...)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}

	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	var body statusResponse

	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if body.Service != "authcore-api" {
		t.Errorf("service = %q, want authcore-api", body.Service)
	}

	if body.Status != "running" {
		t.Errorf("status = %q, want running", body.Status)
	}
}

func TestStatusControllerRejectsUnsupportedMethod(t *testing.T) {
	router, err := httpserver.NewRouter(NewStatusController().Routes()...)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"status = %d, want %d",
			response.Code,
			http.StatusMethodNotAllowed,
		)
	}

	if response.Header().Get("Allow") == "" {
		t.Fatal("expected Allow response header")
	}
}

func TestStatusControllerDoesNotHandleUnknownPaths(t *testing.T) {
	router, err := httpserver.NewRouter(NewStatusController().Routes()...)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf(
			"status = %d, want %d",
			response.Code,
			http.StatusNotFound,
		)
	}
}
