package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

const (
	ReadHeaderTimeout = 10 * time.Second
	ReadTimeout       = 30 * time.Second
	WriteTimeout      = 30 * time.Second
	IdleTimeout       = 120 * time.Second
)

func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: ReadHeaderTimeout,
		ReadTimeout:       ReadTimeout,
		WriteTimeout:      WriteTimeout,
		IdleTimeout:       IdleTimeout,
	}
}

func Serve(ctx context.Context, server *http.Server, shutdownTimeout time.Duration) error {
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	return ServeListener(ctx, server, listener, shutdownTimeout)
}

func ServeListener(ctx context.Context, server *http.Server, listener net.Listener, shutdownTimeout time.Duration) error {
	serveDone := make(chan struct{})
	shutdownResult := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			shutdownResult <- shutdownOrClose(server, shutdownTimeout)
		case <-serveDone:
			shutdownResult <- nil
		}
	}()
	err := server.Serve(listener)
	close(serveDone)
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-shutdownResult
}

func shutdownOrClose(server *http.Server, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := server.Shutdown(ctx)
	if err != nil {
		_ = server.Close()
	}
	return err
}
