package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "time/tzdata"

	"github.com/syathiby/app-be-go/internal/config"
	"github.com/syathiby/app-be-go/internal/database"
	"github.com/syathiby/app-be-go/internal/server"
)

func main() {
	envFile := os.Getenv("API_GO_ENV_FILE")
	if envFile == "" {
		envFile = "/home/hestiaadmin/web/aplikasi.syathiby.id/public_html/.env"
	}

	cfg, err := config.Load(envFile)
	if err != nil {
		log.Fatalf("konfigurasi: %v", err)
	}

	db, err := database.Open(cfg)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           server.Handler(cfg, db),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("app-be-go listen di %s (env=%s db=%s)", cfg.Listen, cfg.AppEnv, cfg.DBName)
		log.Printf("app-be-go konfigurasi: berkas=%s wifi=%q ip_wifi_=%d akun_fcm=%d",
			envFile, cfg.WifiAllowedIP, len(cfg.ProductionOrigins), strings.Count(cfg.FCMServiceAccount, ",")+1)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	sinyal := make(chan os.Signal, 1)
	signal.Notify(sinyal, syscall.SIGINT, syscall.SIGTERM)
	<-sinyal

	ctx, batal := context.WithTimeout(context.Background(), 15*time.Second)
	defer batal()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
