package product

import (
	"log/slog"
	"net/http"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/httpx"
)

// Handler exposes the product use cases over HTTP. It only parses and maps;
// rules live in Service.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/products", h.list)
	mux.HandleFunc("POST /api/products", h.create)
	mux.HandleFunc("GET /api/products/summary", h.summary)
	mux.HandleFunc("GET /api/products/{id}", h.get)
	mux.HandleFunc("PUT /api/products/{id}", h.update)
	mux.HandleFunc("DELETE /api/products/{id}", h.delete)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	params, err := ParseListParams(r.URL.Query().Get)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	res, err := h.svc.List(r.Context(), params)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.ListBody{
		Data: res.Items, Page: params.Page, Limit: params.Limit, Total: res.Total,
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathID(r, "id")
	if perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	p, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.Data(w, http.StatusOK, p)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	in.IsActive = true // default when omitted
	if perr := httpx.DecodeJSON(w, r, &in); perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	p, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.Data(w, http.StatusCreated, p)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathID(r, "id")
	if perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	var in UpdateInput
	if perr := httpx.DecodeJSON(w, r, &in); perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	p, err := h.svc.Update(r.Context(), id, in)
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.Data(w, http.StatusOK, p)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathID(r, "id")
	if perr != nil {
		httpx.Error(w, r, h.logger, perr)
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	sum, err := h.svc.Summary(r.Context())
	if err != nil {
		httpx.Error(w, r, h.logger, err)
		return
	}
	httpx.Data(w, http.StatusOK, sum)
}
