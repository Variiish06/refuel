// Refuel: fuel mileage and receipt tracker. One process: HTTP API + embedded front end.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"refuel/internal/server"
	"refuel/internal/store"
	"refuel/web"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		c := http.Client{Timeout: 3 * time.Second}
		resp, err := c.Get("http://" + env("REFUEL_LISTEN", "127.0.0.1:8097") + "/healthz")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		os.Exit(0)
	}
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("refuel ")

	cfg := server.Config{
		Listen:    env("REFUEL_LISTEN", "127.0.0.1:8097"),
		DataDir:   env("REFUEL_DATA", "/data"),
		DevUser:   os.Getenv("REFUEL_DEV_USER"),
		Web:       web.FS(),
		NtfyURL:   env("REFUEL_NTFY_URL", "http://127.0.0.1:2586"),
		NtfyToken: os.Getenv("REFUEL_NTFY_TOKEN"),
		NtfyTopic: env("REFUEL_NTFY_TOPIC", "general"),
	}
	db, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	srv := server.New(cfg, db)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	srv.StartBackground(ctx)

	hs := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	go func() {
		log.Printf("listening on %s, data in %s", cfg.Listen, cfg.DataDir)
		if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hs.Shutdown(sctx)
	db.Close()
	log.Print("stopped")
}
