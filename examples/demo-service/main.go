/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEMO TARGET SERVICE

 1. Role:
    - Minimal HTTP workload exposing /health, /ready, and /api/v1/info for end-to-end
      validation of the deployment-orchestrator golden path.
 2. Invariants:
    - Zero inline comments below this header.
    - Graceful shutdown on SIGINT/SIGTERM within configured drain deadline.
*/
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type healthPayload struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Version string `json:"version"`
}

type infoPayload struct {
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Version     string `json:"version"`
	Timestamp   string `json:"timestamp"`
}

func main() {
	port := envOrDefault("PORT", "8080")
	serviceName := envOrDefault("SERVICE_NAME", "demo-orders-service")
	version := envOrDefault("SERVICE_VERSION", "1.0.0")
	environment := envOrDefault("ENVIRONMENT", "staging")

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, healthPayload{
			Status:  "ok",
			Service: serviceName,
			Version: version,
		})
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, healthPayload{
			Status:  "ready",
			Service: serviceName,
			Version: version,
		})
	})
	mux.HandleFunc("/api/v1/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, infoPayload{
			Service:     serviceName,
			Environment: environment,
			Version:     version,
			Timestamp:   time.Now().UTC().Format(time.RFC3339),
		})
	})

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("demo-service listening on :%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("server error: %v", err)
	case <-sigCh:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Fatalf("shutdown error: %v", err)
		}
	}
}

func envOrDefault(key string, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
