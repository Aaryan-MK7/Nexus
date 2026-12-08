// Package controller serves development status, not a working job authority.
package controller

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/Aaryan-MK7/Nexus/internal/config"
)

const Version = "0.2.0-dev"
const Service = "nexus-controller"

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Status struct {
	Service string    `json:"service"`
	Version string    `json:"version"`
	Live    bool      `json:"live"`
	Ready   bool      `json:"ready"`
	Status  string    `json:"status"`
	Error   *APIError `json:"error,omitempty"`
}

func DevelopmentStatus() Status {
	return Status{Service: Service, Version: Version, Live: true, Ready: false, Status: "development"}
}

func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := DevelopmentStatus()
		code := http.StatusOK
		switch r.URL.Path {
		case "/healthz", "/readyz", "/version", "/api/v1/status":
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				code = http.StatusMethodNotAllowed
				w.Header().Set("Allow", "GET, HEAD")
				status.Error = &APIError{Code: "method_not_allowed", Message: "status endpoints support GET and HEAD only"}
			} else if r.URL.Path == "/readyz" {
				code = http.StatusServiceUnavailable
				status.Error = &APIError{Code: "not_ready", Message: "durable job storage, authenticated workers and execution are not implemented"}
			}
		default:
			code = http.StatusNotImplemented
			status.Error = &APIError{Code: "not_implemented", Message: "product APIs are not implemented; no work was accepted"}
		}
		if status.Error != nil {
			status.Status = status.Error.Code
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(code)
		if r.Method != http.MethodHead {
			_ = json.NewEncoder(w).Encode(status)
		}
	})
}

// Serve owns and closes the supplied listener, including on cancellation.
func Serve(ctx context.Context, listener net.Listener, cfg config.Controller, logger *slog.Logger) error {
	defer listener.Close()
	if err := cfg.Validate(); err != nil {
		return err
	}
	if logger == nil {
		return errors.New("logger is required")
	}
	// Defense in depth: callers cannot bypass config validation with a public listener.
	if err := config.LoopbackAddress(listener.Addr().String()); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	server := &http.Server{
		Handler:           Handler(),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 * 1024,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	logger.Info("controller listening", "address", listener.Addr().String(), "version", Version, "ready", false)
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			<-result
			return err
		}
		err := <-result
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
