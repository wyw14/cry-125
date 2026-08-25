package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/wyw14/cry-125/internal/service"
)

type Server struct {
	http *http.Server
	app  *service.App
}

func NewServer(address string, app *service.App) (*Server, error) {
	if address == "" || app == nil {
		return nil, fmt.Errorf("server address and app are required")
	}
	return &Server{
		app: app,
		http: &http.Server{
			Addr:              address,
			Handler:           Router(app),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       60 * time.Second,
		},
	}, nil
}

func (s *Server) ListenAndServe(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.http.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.http.Addr, err)
	}
	if err := s.app.StartControllers(ctx); err != nil {
		listener.Close()
		return err
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- s.http.Serve(listener)
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownErr := s.http.Shutdown(shutdownCtx)
		controllerErr := s.app.StopControllers()
		if shutdownErr != nil {
			return shutdownErr
		}
		return controllerErr
	case err := <-errCh:
		s.app.StopControllers()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
