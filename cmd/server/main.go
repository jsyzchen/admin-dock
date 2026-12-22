package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/local/admin-dock/internal/app"
)

func main() {
	if err := loadDotEnv(".env"); err != nil {
		log.Printf("warning: load .env: %v", err)
	}

	port := envOr("PORT", "3000")
	dataDir := envOr("DATA_DIR", "./data")
	staticDir := envOr("STATIC_DIR", "./client/dist")

	authCfg, err := app.AuthConfigFromEnv()
	if err != nil {
		log.Fatalf("load auth config: %v", err)
	}

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("create data directory: %v", err)
	}

	store, err := app.OpenStore(filepath.Join(dataDir, "admin-dock.db"))
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer store.Close()

	auth, err := app.NewAuthManager(authCfg, store)
	if err != nil {
		log.Fatalf("init auth: %v", err)
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           app.NewHandlerWithAuth(store, staticDir, auth),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		if auth.Enabled() {
			log.Printf("Admin Dock listening on http://0.0.0.0:%s (auth enabled)", port)
		} else {
			log.Printf("Admin Dock listening on http://0.0.0.0:%s (auth disabled)", port)
		}
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancelShutdown := signalContext(8 * time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
