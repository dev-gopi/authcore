package ratelimit

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/cache"
	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

type Store interface {
	ConsumeRateLimitDimensions(context.Context, string, []cache.RateLimitDimension, cache.RateLimitKeyRing) (cache.RateLimitResult, error)
}

type Middleware struct {
	store      Store
	keyRing    cache.RateLimitKeyRing
	registry   *Registry
	logger     *slog.Logger
	observer   Observer
	ipResolver IPResolver
}

func NewMiddleware(
	store Store,
	keyRing cache.RateLimitKeyRing,
	registry *Registry,
	logger *slog.Logger,
	observer Observer,
	trustedProxyCIDRs []string,
) (*Middleware, error) {
	if store == nil {
		return nil, errors.New("rate limit store is required")
	}
	if len(keyRing.Versions()) == 0 {
		return nil, errors.New("rate limit HMAC key ring is required")
	}
	if registry == nil {
		return nil, errors.New("rate limit policy registry is required")
	}
	if logger == nil {
		return nil, errors.New("rate limit logger is required")
	}
	if observer == nil {
		observer = NewMetrics()
	}
	ipResolver, err := NewIPResolver(trustedProxyCIDRs)
	if err != nil {
		return nil, errors.New("invalid trusted proxy CIDR configuration")
	}
	return &Middleware{
		store: store, keyRing: keyRing, registry: registry,
		logger: logger, observer: observer, ipResolver: ipResolver,
	}, nil
}

func (m *Middleware) Metrics() *Metrics {
	if m == nil {
		return nil
	}
	metrics, _ := m.observer.(*Metrics)
	return metrics
}

// ForPolicy returns route-scoped middleware. Authentication middleware that
// establishes identity, tenant, client, device or session context must be
// declared before this middleware (the first route middleware is outermost).
func (m *Middleware) ForPolicy(policyName string) (httpserver.Middleware, error) {
	if m == nil || m.registry == nil {
		return nil, errors.New("rate limit middleware is not initialized")
	}
	policy, exists := m.registry.Policy(policyName)
	if !exists {
		return nil, errors.New("unknown rate limit policy")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			dimensions := make([]cache.RateLimitDimension, 0, len(policy.Dimensions))
			missingRequired := false
			for _, configured := range policy.Dimensions {
				identifier, found := requestDimension(r, configured.Dimension, m.ipResolver)
				if !found {
					if configured.Required {
						missingRequired = true
						break
					}
					continue
				}
				dimensions = append(dimensions, cache.RateLimitDimension{
					Name:                string(configured.Dimension),
					Identifier:          identifier,
					Rule:                configured.Rule,
					MaxProgressiveDelay: configured.MaxProgressiveDelay,
				})
			}

			if missingRequired || len(dimensions) == 0 {
				m.observer.ObserveRateLimit(r.Context(), Observation{Policy: policy.Name, Decision: "configuration_error"})
				m.logger.Error("rate limit policy could not resolve required dimensions", "policy", policy.Name)
				if policy.FailureMode == FailOpen {
					next.ServeHTTP(w, r)
					return
				}
				writeUnavailable(w, r)
				return
			}

			result, err := m.store.ConsumeRateLimitDimensions(r.Context(), policy.Name, dimensions, m.keyRing)
			if err != nil {
				m.observer.ObserveRateLimit(r.Context(), Observation{Policy: policy.Name, Decision: "backend_error"})
				m.logger.Error("rate limit backend operation failed", "policy", policy.Name)
				if policy.FailureMode == FailOpen {
					next.ServeHTTP(w, r)
					return
				}
				writeUnavailable(w, r)
				return
			}

			setRateLimitHeaders(w, policy.Name, result)
			if !result.Allowed {
				m.observer.ObserveRateLimit(r.Context(), Observation{Policy: policy.Name, Decision: "rejected"})
				w.Header().Set("Retry-After", secondsHeader(result.RetryAfter))
				writeTooManyRequests(w, r)
				return
			}
			m.observer.ObserveRateLimit(r.Context(), Observation{Policy: policy.Name, Decision: "allowed"})
			next.ServeHTTP(w, r)
		})
	}, nil
}

func setRateLimitHeaders(w http.ResponseWriter, policy string, result cache.RateLimitResult) {
	policyValue := strconv.Quote(policy) + ";q=" + integerHeader(result.Limit) + ";w=" + secondsHeader(result.PolicyWindow)
	limitValue := strconv.Quote(policy) + ";a=" + integerHeader(result.Remaining)
	if !result.Allowed {
		limitValue += ";w=" + secondsHeader(result.RetryAfter)
	}
	w.Header().Set("RateLimit-Policy", policyValue)
	w.Header().Set("RateLimit", limitValue)
}

func integerHeader(value int) string {
	if value < 0 {
		return "0"
	}
	return strconv.Itoa(value)
}

func secondsHeader(duration time.Duration) string {
	seconds := int64(math.Ceil(duration.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	return strconv.FormatInt(seconds, 10)
}

func writeTooManyRequests(w http.ResponseWriter, r *http.Request) {
	publicError, _ := httpserver.NewPublicError(
		http.StatusTooManyRequests,
		"rate_limit_exceeded",
		"Too many requests. Try again later.",
	)
	_ = httpserver.WriteError(w, r, publicError)
}

func writeUnavailable(w http.ResponseWriter, r *http.Request) {
	_ = httpserver.WriteServiceUnavailable(
		w,
		r,
		"rate_limit_unavailable",
		"The service is temporarily unavailable.",
	)
}
