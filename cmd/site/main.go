// Command site runs the demo and, when configured, the single-owner site.
package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Leonmakes/tesla-site/internal/site"
)

var events = log.New(os.Stderr, "", log.LstdFlags)

func main() {
	log.SetOutput(io.Discard)
	if err := run(); err != nil {
		events.Fatal(err)
	}
}

func run() error {
	app, err := site.Open(os.Getenv)
	if err != nil {
		return err
	}
	defer app.Close()
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	// Emit fixed service events only. Even malformed requests and handler
	// panics must not send callback URLs, headers or coordinates to logs.
	srv := http.Server{Addr: addr, Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				exchange, cancel := context.WithTimeout(ctx, 20*time.Second)
				if err := app.Refresh(exchange); err != nil && ctx.Err() == nil {
					events.Print("车主授权刷新未完成")
				}
				cancel()
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	var serveErr error
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
		}
		serveErr = <-done
	case serveErr = <-done:
		stop()
	}
	<-workerDone
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.New("站点监听失败")
	}
	return nil
}
