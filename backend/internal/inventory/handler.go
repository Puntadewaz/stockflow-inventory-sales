package inventory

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
	mux.HandleFunc("POST /api/products/{id}/stock", h.adjust)
	mux.HandleFunc("GET /api/products/{id}/movements", h.movements)
}

func (h *Handler) adjust(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathID(r, "id")
	if perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	var in AdjustInput
	if perr := httpx.DecodeJSON(w, r, &in); perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	p, err := h.svc.Adjust(r.Context(), id, in)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.Data(w, http.StatusCreated, p)
}

func (h *Handler) movements(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathID(r, "id")
	if perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	page, limit, perr := httpx.PageParams(r)
	if perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	res, err := h.svc.Movements(r.Context(), id, page, limit)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.ListBody{
		Data: res.Items, Page: page, Limit: limit, Total: res.Total,
	})
}
