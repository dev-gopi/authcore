package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testJSONPayload struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestWriteJSONWritesConsistentResponse(t *testing.T) {
	response := httptest.NewRecorder()

	payload := testJSONPayload{
		Name:  "AuthCore",
		Count: 10,
	}

	err := WriteJSON(response, http.StatusCreated, payload)
	if err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusCreated)
	}

	if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}

	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	var actual testJSONPayload

	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if actual != payload {
		t.Fatalf("response = %+v, want %+v", actual, payload)
	}
}

func TestWriteJSONRejectsInvalidStatus(t *testing.T) {
	tests := []int{
		0,
		http.StatusOK - 1,
		http.StatusNoContent,
		http.StatusResetContent,
		http.StatusMultipleChoices,
		http.StatusInternalServerError,
	}

	for _, status := range tests {
		t.Run(http.StatusText(status), func(t *testing.T) {
			response := httptest.NewRecorder()

			err := WriteJSON(response, status, testJSONPayload{})
			if err == nil {
				t.Fatal("expected invalid status error")
			}

			if response.Header().Get("Content-Type") != "" {
				t.Fatal("headers must not be written for invalid status")
			}
		})
	}
}

func TestWriteJSONRejectsUnencodablePayload(t *testing.T) {
	response := httptest.NewRecorder()

	err := WriteJSON(response, http.StatusOK, make(chan int))
	if err == nil {
		t.Fatal("expected JSON encoding error")
	}

	if response.Header().Get("Content-Type") != "" {
		t.Fatal("headers must not be written after encoding failure")
	}
}

func TestWriteJSONRejectsNilWriter(t *testing.T) {
	var response http.ResponseWriter

	err := WriteJSON(response, http.StatusOK, testJSONPayload{})

	if err == nil {
		t.Fatal("expected nil writer error")
	}
}

func TestDecodeJSONAcceptsValidPayload(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(`{"name":"AuthCore","count":10}`),
	)

	var payload testJSONPayload

	if err := DecodeJSON(request, &payload); err != nil {
		t.Fatalf("DecodeJSON() error = %v", err)
	}

	expected := testJSONPayload{
		Name:  "AuthCore",
		Count: 10,
	}

	if payload != expected {
		t.Fatalf("payload = %+v, want %+v", payload, expected)
	}
}

func TestDecodeJSONAcceptsTrailingWhitespace(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader("{\"name\":\"AuthCore\"} \n\t"),
	)

	var payload testJSONPayload

	if err := DecodeJSON(request, &payload); err != nil {
		t.Fatalf("DecodeJSON() error = %v", err)
	}
}

func TestDecodeJSONRejectsEmptyBody(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(""),
	)

	var payload testJSONPayload

	err := DecodeJSON(request, &payload)
	assertJSONPublicError(t, err, "request_body_required")
}

func TestDecodeJSONRejectsMalformedJSON(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(`{"name":`),
	)

	var payload testJSONPayload

	err := DecodeJSON(request, &payload)
	assertJSONPublicError(t, err, "invalid_json")
}

func TestDecodeJSONRejectsUnknownFields(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(`{"name":"AuthCore","unknown":"value"}`),
	)

	var payload testJSONPayload

	err := DecodeJSON(request, &payload)
	assertJSONPublicError(t, err, "invalid_request_body")
}

func TestDecodeJSONRejectsIncorrectFieldTypes(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(`{"name":"AuthCore","count":"ten"}`),
	)

	var payload testJSONPayload

	err := DecodeJSON(request, &payload)
	assertJSONPublicError(t, err, "invalid_request_body")
}

func TestDecodeJSONRejectsMultipleJSONValues(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(`{"name":"first"} {"name":"second"}`),
	)

	var payload testJSONPayload

	err := DecodeJSON(request, &payload)
	assertJSONPublicError(t, err, "multiple_json_values")
}

func TestDecodeJSONRejectsInvalidTrailingContent(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(`{"name":"AuthCore"} invalid`),
	)

	var payload testJSONPayload

	err := DecodeJSON(request, &payload)
	assertJSONPublicError(t, err, "invalid_json")
}

func TestDecodeJSONPreservesBodyLimitError(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(`{"name":"AuthCore","count":10}`),
	)

	request.Body = http.MaxBytesReader(
		httptest.NewRecorder(),
		request.Body,
		8,
	)

	var payload testJSONPayload

	err := DecodeJSON(request, &payload)

	var bodyLimitError *http.MaxBytesError

	if !errors.As(err, &bodyLimitError) {
		t.Fatalf("expected MaxBytesError, received %v", err)
	}
}

func TestDecodeJSONRejectsNilRequest(t *testing.T) {
	var request *http.Request

	var payload testJSONPayload

	if err := DecodeJSON(request, &payload); err == nil {
		t.Fatal("expected nil request error")
	}
}

func TestDecodeJSONRejectsInvalidDestination(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader(`{"name":"AuthCore"}`),
	)

	tests := []struct {
		name        string
		destination any
	}{
		{name: "nil destination", destination: nil},
		{name: "non-pointer destination", destination: testJSONPayload{}},
		{name: "nil pointer destination", destination: (*testJSONPayload)(nil)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := DecodeJSON(request, test.destination)

			if err == nil {
				t.Fatal("expected destination validation error")
			}
		})
	}
}

func assertJSONPublicError(t *testing.T, err error, expectedCode string) {
	t.Helper()

	if err == nil {
		t.Fatal("expected JSON request error")
	}

	var publicError *PublicError

	if !errors.As(err, &publicError) {
		t.Fatalf("expected PublicError, received %T: %v", err, err)
	}

	if publicError.code != expectedCode {
		t.Fatalf("error code = %q, want %q", publicError.code, expectedCode)
	}

	if publicError.statusCode != http.StatusBadRequest {
		t.Fatalf(
			"status code = %d, want %d",
			publicError.statusCode,
			http.StatusBadRequest,
		)
	}
}
