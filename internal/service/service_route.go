package service

import (
	"billing-service/internal/handler"

	chimw "github.com/go-chi/chi/v5/middleware"
)

func (srv *Service) route() {
	srv.mux.Use(chimw.RealIP)
	srv.mux.Use(chimw.RequestID)
	srv.mux.Use(chimw.Recoverer)

	srv.mux.Mount("/", handler.Mount())
}
