package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

type Server struct {
	server *http.Server

	mu      sync.Mutex
	started bool
}

func New(cfg config.ServerConfig, handler http.Handler) (*Server, error) {
	if handler == nil {
		return nil, errors.New("HTTP handler is required")
	}

	host, portText, err := net.SplitHostPort(cfg.Address)
	if err != nil || host == "" {
		return nil, errors.New("HTTP server address must be host:port")
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return nil, errors.New("HTTP server port must be between 1 and 65535")
	}

	if cfg.ReadTimeout <= 0 {
		return nil, errors.New("HTTP read timeout must be positive")
	}

	if cfg.WriteTimeout <= 0 {
		return nil, errors.New("HTTP write timeout must be positive")
	}

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           RequestIDMiddleware(handler),
		ReadTimeout:       cfg.ReadTimeout,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	return &Server{server: server}, nil
}

func (s *Server) Run(
	ctx context.Context,
	shutdownTimeout time.Duration,
	logger *slog.Logger,
) error {
	if s == nil || s.server == nil {
		return errors.New("HTTP server is not initialized")
	}

	if ctx == nil {
		return errors.New("application context is required")
	}

	if logger == nil {
		return errors.New("logger is required")
	}

	if shutdownTimeout <= 0 {
		return errors.New("shutdown timeout must be positive")
	}

	s.mu.Lock()

	if s.started {
		s.mu.Unlock()
		return errors.New("HTTP server has already been started")
	}

	s.started = true
	s.mu.Unlock()

	listener, err := net.Listen("tcp", s.server.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.server.Addr, err)
	}

	serveErrors := make(chan error, 1)

	go func() {
		serveErrors <- s.server.Serve(listener)
	}()

	logger.Info(
		"HTTP server started",
		"address", listener.Addr().String(),
	)

	select {
	case serveErr := <-serveErrors:
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server stopped unexpectedly: %w", serveErr)
		}

		return nil

	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(
			context.Background(),
			shutdownTimeout,
		)
		defer cancel()

		if err := s.server.Shutdown(shutdownContext); err != nil {
			closeErr := s.server.Close()
			serveErr := <-serveErrors

			if closeErr != nil {
				return errors.Join(
					fmt.Errorf("graceful HTTP shutdown failed: %w", err),
					fmt.Errorf("force close HTTP server: %w", closeErr),
				)
			}

			if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				return errors.Join(
					fmt.Errorf("graceful HTTP shutdown failed: %w", err),
					fmt.Errorf("HTTP server termination: %w", serveErr),
				)
			}

			return fmt.Errorf("graceful HTTP shutdown failed: %w", err)
		}

		serveErr := <-serveErrors

		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server termination: %w", serveErr)
		}

		logger.Info("HTTP server stopped gracefully")

		return nil
	}
}
