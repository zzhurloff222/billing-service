package handler

import (
	"encoding/json"
	"net/http"
)

type handler struct {}

func (h *handler) ping(w http.ResponseWriter, r *http.Request) {
	enc := json.NewEncoder(w)
	enc.Encode(map[string]string{"status": "ok"})
}