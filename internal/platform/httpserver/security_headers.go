package httpserver

import "net/http"

// SecurityHeadersMiddleware applies the default security policy
// to every AuthCore API response.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()

		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")

		headers.Set(
			"Content-Security-Policy",
			"default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'",
		)

		headers.Set("Referrer-Policy", "no-referrer")

		headers.Set(
			"Permissions-Policy",
			"camera=(), microphone=(), geolocation=()",
		)

		headers.Set("Cross-Origin-Resource-Policy", "same-origin")
		headers.Set("Cache-Control", "no-store")

		next.ServeHTTP(w, r)
	})
}
