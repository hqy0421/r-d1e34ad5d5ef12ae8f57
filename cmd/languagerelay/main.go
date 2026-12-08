package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"languagerelay/internal/archive"
	"languagerelay/internal/confirm"
	"languagerelay/internal/httpapi"
	"languagerelay/internal/notebook"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "HTTP listen address")
	dir := flag.String("data", "./var/shows", "directory for imported shows")
	flag.Parse()

	store, err := archive.Open(*dir)
	if err != nil {
		slog.Error("open archive", "error", err)
		os.Exit(1)
	}

	notebook, err := notebook.Open(filepath.Join(*dir, "follow-ups"))
	if err != nil {
		slog.Error("open follow-up archive", "error", err)
		os.Exit(1)
	}

	confirmations, err := confirm.Open(filepath.Join(*dir, "confirmations"))
	if err != nil {
		slog.Error("open confirmation archive", "error", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr: *addr, Handler: httpapi.WithWorkbench(store, notebook, confirmations), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errs := make(chan error, 1)
	go func() {
		slog.Info("LanguageRelay", "addr", *addr)
		errs <- server.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			slog.Error("shutdown", "error", err)
			os.Exit(1)
		}
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("serve", "error", err)
			os.Exit(1)
		}
	}
}
