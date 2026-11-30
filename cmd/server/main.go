// Perintah server menjalankan Dompet API.
//
// Konfigurasi lewat variabel lingkungan:
//
//	ADDR       alamat dengar (bawaan ":8080")
//	DATA_FILE  berkas penyimpanan JSON (bawaan "data/dompet.json"; kosongkan agar hanya di memori)
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Afirdo06/dompet-api/internal/api"
	"github.com/Afirdo06/dompet-api/internal/service"
	"github.com/Afirdo06/dompet-api/internal/store"
)

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	st, err := store.Open(env("DATA_FILE", "data/dompet.json"))
	if err != nil {
		log.Error("gagal membuka penyimpanan", "error", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              env("ADDR", ":8080"),
		Handler:           api.New(service.New(st, time.Now), log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Berhenti dengan rapi saat menerima Ctrl+C atau SIGTERM (misalnya dari Docker).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info("server berjalan", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server berhenti karena galat", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("mematikan server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown tidak mulus", "error", err)
	}
}
