package order

import (
	"log/slog"
	"net/http"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/httpx"
)

type Handler struct {
	svc    *Service
	logger *slog.Logger
}

func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/orders", h.create)
	mux.HandleFunc("GET /api/orders/{id}", h.get)
	mux.HandleFunc("POST /api/orders/{id}/cancel", h.cancel)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if perr := httpx.DecodeJSON(w, r, &in); perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	o, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.Data(w, http.StatusCreated, o)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathID(r, "id")
	if perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	o, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.Data(w, http.StatusOK, o)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathID(r, "id")
	if perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	o, err := h.svc.Cancel(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.Data(w, http.StatusOK, o)
}
