# AuthCore HTTP API Conventions

## 1. Handler architecture

Every HTTP request follows this architecture:

Router
  -> Controller
  -> Service interface
  -> Service implementation
  -> Repository interface
  -> Repository implementation

Responsibilities:

- Router: route registration and route-specific middleware.
- Controller: HTTP request handling, response formatting and error mapping.
- Service: application operations and business rules.
- Repository: persistence operations.

Controllers must not query PostgreSQL or Redis directly.

Services must not depend on HTTP transport packages.

## 2. Route registration

Routes belong to their respective modules.

Each module exposes its routes through its HTTP transport package.

Example:

    func (c UserController) Routes() []httpserver.Route {
        return []httpserver.Route{
            {
                Method:  http.MethodPost,
                Pattern: "/api/v1/users",
                Handler: http.HandlerFunc(c.CreateUser),
                Middleware: []httpserver.Middleware{
                    httpserver.NewJSONContentTypeMiddleware(),
                },
            },
        }
    }

Middleware must be attached only where required.

The first middleware in the route's Middleware slice is the outermost
route middleware.

## 3. Request Content-Type

JSON request endpoints accept:

- application/json
- application/*+json

Only UTF-8 JSON is supported.

Use NewJSONContentTypeMiddleware() for endpoints requiring JSON.

Do not apply JSON Content-Type validation globally.

OAuth token endpoints using application/x-www-form-urlencoded must
not use JSON Content-Type middleware.

HTTP 415 is returned for unsupported media types.

## 4. JSON request decoding

Use:

    httpserver.DecodeJSON(r, &request)

DecodeJSON:

- Requires a non-nil request and pointer destination.
- Rejects empty request bodies.
- Rejects malformed JSON.
- Rejects unknown JSON fields.
- Rejects multiple top-level JSON values.
- Rejects invalid trailing content.
- Preserves request-body size errors.

DecodeJSON does not validate the Content-Type header or enforce business
validation rules.

Request-body size enforcement belongs to the global
request-body-limit middleware.

## 5. Request validation

Validation must happen at the appropriate layer.

Controller responsibilities:

- Decode the HTTP request.
- Check transport-specific requirements.
- Map known application errors into safe HTTP responses.

Application and service responsibilities:

- Required business fields.
- Field length and format constraints.
- Cross-field validation.
- Authorization and ownership checks.
- Business invariants.
- State-transition rules.

Do not put business validation into a generic HTTP decoder.

Do not make services depend on HTTP response types.

## 6. JSON success responses

Use:

    httpserver.WriteJSON(w, http.StatusOK, response)

WriteJSON:

- Encodes the payload before committing response headers.
- Sets application/json; charset=utf-8.
- Sets Cache-Control: no-store.
- Writes the requested body-bearing 2xx status.
- Returns encoding or response-writing errors.

Do not manually create JSON response formats in individual controllers.

## 7. Error responses

Use the centralized:

    httpserver.WriteError(w, r, err)

PublicError is reserved for safe client-facing 4xx errors.

Unknown internal errors become generic HTTP 500 responses.

Do not expose:

- SQL errors.
- Database details.
- Stack traces.
- Internal infrastructure messages.
- Secrets or credentials.
- Sensitive request contents.

Existing request-body limit errors are mapped to HTTP 413.

Do not attempt to write a second response after the response headers
or body have already been committed.

## 8. Error response structure

All centralized errors follow this structure:

    {
        "error": {
            "code": "invalid_request_body",
            "message": "Request body does not match the expected JSON structure.",
            "request_id": "request-id"
        }
    }

The request ID is included when available.

## 9. HTTP method handling

Use explicit HTTP methods in route registrations.

Unsupported methods must return HTTP 405 and an Allow response header.

Unknown paths must return HTTP 404.

## 10. Sensitive responses and logging

Authentication, authorization, token and account-management endpoints
must not expose sensitive information in responses.

Do not log:

- Passwords.
- Access or refresh tokens.
- Authorization headers.
- Cookies.
- OTP values.
- Recovery codes.
- Private keys.
- Full authentication request bodies.

Use request IDs to correlate application logs with HTTP requests.

## 11. Testing expectations

Every controller should test:

- Successful response.
- Invalid request.
- Unsupported method.
- Unknown route where applicable.
- Safe error response.
- Expected response headers.
- Sensitive-data non-disclosure.

Service and repository behavior must also have their own appropriate tests.
