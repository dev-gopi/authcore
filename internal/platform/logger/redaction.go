package logger

import (
	"context"
	"log/slog"
	"strings"
)

const redactedValue = "[REDACTED]"

type redactingHandler struct {
	next   slog.Handler
	groups []string
}

var sensitiveKeyFragments = []string{
	"password",
	"passwd",
	"pwd",
	"secret",
	"token",
	"authorization",
	"proxyauthorization",
	"cookie",
	"apikey",
	"privatekey",
	"signingkey",
	"encryptionkey",
	"credential",
	"unseal",
	"shamirshare",
	"recoverycode",
	"codeverifier",
	"clientassertion",
	"totpseed",
	"passcode",
	"otp",
}

func newRedactingHandler(next slog.Handler) slog.Handler {
	return &redactingHandler{
		next: next,
	}
}

func (h *redactingHandler) Enabled(
	ctx context.Context,
	level slog.Level,
) bool {
	return h.next.Enabled(ctx, level)
}

func (h *redactingHandler) Handle(
	ctx context.Context,
	record slog.Record,
) error {
	safeRecord := slog.NewRecord(
		record.Time,
		record.Level,
		record.Message,
		record.PC,
	)

	record.Attrs(func(attr slog.Attr) bool {
		safeRecord.AddAttrs(redactAttribute(attr, h.groups))
		return true
	})

	return h.next.Handle(ctx, safeRecord)
}

func (h *redactingHandler) WithAttrs(
	attrs []slog.Attr,
) slog.Handler {
	safeAttrs := make([]slog.Attr, 0, len(attrs))

	for _, attr := range attrs {
		safeAttrs = append(
			safeAttrs,
			redactAttribute(attr, h.groups),
		)
	}

	return &redactingHandler{
		next:   h.next.WithAttrs(safeAttrs),
		groups: append([]string(nil), h.groups...),
	}
}

func (h *redactingHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	groups := append([]string(nil), h.groups...)
	groups = append(groups, name)

	return &redactingHandler{
		next:   h.next.WithGroup(name),
		groups: groups,
	}
}

func redactAttribute(attr slog.Attr, groups []string) slog.Attr {
	if isSensitiveKey(attr.Key) || hasSensitiveGroup(groups) {
		return slog.String(attr.Key, redactedValue)
	}

	value := attr.Value.Resolve()

	if value.Kind() != slog.KindGroup {
		return slog.Attr{
			Key:   attr.Key,
			Value: value,
		}
	}

	nestedGroups := append([]string(nil), groups...)
	nestedGroups = append(nestedGroups, attr.Key)

	children := value.Group()
	safeChildren := make([]slog.Attr, 0, len(children))

	for _, child := range children {
		safeChildren = append(
			safeChildren,
			redactAttribute(child, nestedGroups),
		)
	}

	return slog.Attr{
		Key:   attr.Key,
		Value: slog.GroupValue(safeChildren...),
	}
}

func isSensitiveKey(key string) bool {
	normalized := normalizeKey(key)

	if normalized == "" {
		return false
	}

	for _, fragment := range sensitiveKeyFragments {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}

	return false
}

func hasSensitiveGroup(groups []string) bool {
	for _, group := range groups {
		if isSensitiveKey(group) {
			return true
		}
	}

	return false
}

func normalizeKey(key string) string {
	var normalized strings.Builder

	for _, character := range strings.ToLower(key) {
		if character >= 'a' && character <= 'z' ||
			character >= '0' && character <= '9' {
			normalized.WriteRune(character)
		}
	}

	return normalized.String()
}
