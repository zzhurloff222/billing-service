package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func Mount() http.Handler {
	var (
		mux = chi.NewRouter()
		h   = handler{}
	)
	mux.Get("/ping", h.ping)
	return mux
}