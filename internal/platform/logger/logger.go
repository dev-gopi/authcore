package logger

import (
	"errors"
	"io"
	"log/slog"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

func New(cfg config.LoggingConfig, output io.Writer) (*slog.Logger, error) {
	if output == nil {
		return nil, errors.New("logger output is required")
	}

	var level slog.Level

	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		return nil, errors.New("unsupported logging level")
	}

	options := &slog.HandlerOptions{
		Level: level,
	}

	var handler slog.Handler

	switch cfg.Format {
	case "json":
		handler = slog.NewJSONHandler(output, options)
	case "text":
		handler = slog.NewTextHandler(output, options)
	default:
		return nil, errors.New("unsupported logging format")
	}

	handler = newRedactingHandler(handler)

	return slog.New(handler), nil
}
