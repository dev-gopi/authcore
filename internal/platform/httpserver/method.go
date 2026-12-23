package httpserver

import (
	"errors"
	"net/http"
	"sort"
	"strings"
)

func NewMethodMiddleware(methods ...string) (Middleware, error) {
	if len(methods) == 0 {
		return nil, errors.New(
			"at least one valid HTTP method is required",
		)
	}

	allowed := make(map[string]struct{}, len(methods))
	ordered := make([]string, 0, len(methods))

	for _, method := range methods {
		if !validHTTPMethod(method) {
			return nil, errors.New("invalid HTTP method")
		}

		if _, exists := allowed[method]; exists {
			return nil, errors.New("duplicate HTTP method")
		}

		allowed[method] = struct{}{}
		ordered = append(ordered, method)
	}

	sort.Strings(ordered)
	allowHeader := strings.Join(ordered, ", ")

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, exists := allowed[r.Method]; !exists {
				w.Header().Set("Allow", allowHeader)

				apiError, err := NewPublicError(
					http.StatusMethodNotAllowed,
					"method_not_allowed",
					"HTTP method is not allowed for this endpoint.",
				)
				if err != nil {
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					return
				}

				_ = WriteError(w, r, apiError)
				return
			}

			next.ServeHTTP(w, r)
		})
	}, nil
}

func validHTTPMethod(method string) bool {
	if method == "" {
		return false
	}

	for _, character := range method {
		uppercase := character >= 'A' && character <= 'Z'
		digit := character >= '0' && character <= '9'
		special := strings.ContainsRune("!#$%&'*+-.^_`|~", character)

		if !uppercase && !digit && !special {
			return false
		}
	}

	return true
}
