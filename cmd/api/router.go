package main

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
)

func newRouter(logger *slog.Logger) *chi.Mux {
	router := chi.NewRouter()
	router.Use(chiMiddleware.RequestID)
	// router.Use(middleware.RequestLogger(logger))
	// router.Use(middleware.Recover(logger))
	router.Get("/health", healthHandler)

	return router
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
