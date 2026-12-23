package cache

import (
	"errors"
	"net/url"
	"strings"
)

// environmentKeyPrefix creates an isolated Redis prefix for one
// application environment.
//
// Example:
//
//	authcore:development:
//	authcore:production:
func environmentKeyPrefix(basePrefix, environment string) (string, error) {
	if basePrefix == "" ||
		strings.TrimSpace(basePrefix) != basePrefix ||
		len(basePrefix) > 128 ||
		!strings.HasSuffix(basePrefix, ":") ||
		strings.ContainsAny(basePrefix, " \t\r\n") {
		return "", errors.New("invalid Redis base key prefix")
	}

	switch environment {
	case "development", "test", "production":
	default:
		return "", errors.New("invalid Redis application environment")
	}

	return basePrefix + environment + ":", nil
}

// Key creates a fully namespaced Redis key.
//
// Key structure:
//
//	base-prefix:environment:module:resource:escaped-identifier
//
// Module and resource are restricted to lowercase identifiers.
// The identifier is URL-escaped so separators cannot create ambiguous
// key structures.
func (r *Redis) Key(
	module string,
	resource string,
	identifier string,
) (string, error) {
	if r == nil || r.keyPrefix == "" {
		return "", errors.New("Redis namespace is not initialized")
	}

	if !validNamespaceSegment(module) {
		return "", errors.New("invalid Redis module namespace")
	}

	if !validNamespaceSegment(resource) {
		return "", errors.New("invalid Redis resource namespace")
	}

	if identifier == "" || len(identifier) > 512 {
		return "", errors.New("Redis key identifier must contain 1 to 512 bytes")
	}

	return r.keyPrefix +
		module + ":" +
		resource + ":" +
		url.QueryEscape(identifier), nil
}

func validNamespaceSegment(value string) bool {
	if len(value) < 1 || len(value) > 64 {
		return false
	}

	for index, character := range value {
		valid := character >= 'a' && character <= 'z' ||
			character >= '0' && character <= '9' ||
			character == '_' ||
			character == '-'

		if !valid {
			return false
		}

		if index == 0 && (character < 'a' || character > 'z') {
			return false
		}
	}

	return true
}
