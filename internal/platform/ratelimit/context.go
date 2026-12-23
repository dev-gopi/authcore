package ratelimit

import (
	"context"
	"net/http"
	"net/mail"
	"strings"
)

type contextKey struct{}

type dimensionsContext map[Dimension]string

// WithDimension adds a trusted, already authenticated or controller-resolved
// dimension to a request context. Never populate tenant/client values directly
// from untrusted headers or query parameters.
func WithDimension(ctx context.Context, dimension Dimension, value string) context.Context {
	if ctx == nil {
		return nil
	}
	value = strings.TrimSpace(value)
	if !validDimension(dimension) || value == "" || len(value) > 512 {
		return ctx
	}
	current, _ := ctx.Value(contextKey{}).(dimensionsContext)
	copyOf := make(dimensionsContext, len(current)+1)
	for key, item := range current {
		copyOf[key] = item
	}
	copyOf[dimension] = value
	return context.WithValue(ctx, contextKey{}, copyOf)
}

func WithIdentity(ctx context.Context, value string) context.Context {
	return WithDimension(ctx, DimensionIdentity, NormalizeIdentifier(value))
}

func WithClient(ctx context.Context, value string) context.Context {
	return WithDimension(ctx, DimensionClient, value)
}

func WithTenant(ctx context.Context, value string) context.Context {
	return WithDimension(ctx, DimensionTenant, value)
}

func WithDevice(ctx context.Context, value string) context.Context {
	return WithDimension(ctx, DimensionDevice, value)
}

func WithSession(ctx context.Context, value string) context.Context {
	return WithDimension(ctx, DimensionSession, value)
}

func requestDimension(r *http.Request, dimension Dimension, ipResolver IPResolver) (string, bool) {
	if dimension == DimensionGlobal {
		return "global", true
	}
	if dimension == DimensionIP {
		if ipResolver == nil {
			return remoteIP(r.RemoteAddr)
		}
		return ipResolver(r)
	}
	values, _ := r.Context().Value(contextKey{}).(dimensionsContext)
	value := strings.TrimSpace(values[dimension])
	return value, value != ""
}

// NormalizeIdentifier normalizes case-insensitive account identifiers without
// attempting to reinterpret opaque IDs, phone numbers or externally issued IDs.
func NormalizeIdentifier(value string) string {
	value = strings.TrimSpace(value)
	if address, err := mail.ParseAddress(value); err == nil && address.Address == value {
		return strings.ToLower(address.Address)
	}
	return value
}
