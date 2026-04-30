package service

import (
	"encoding/json"
	"net/http"

	chimw "github.com/go-chi/chi/v5/middleware"
)

func (srv *Service) route() {
	srv.mux.Use(chimw.RealIP)
	srv.mux.Use(chimw.RequestID)
	srv.mux.Use(chimw.Recoverer)

	srv.mux.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
}
