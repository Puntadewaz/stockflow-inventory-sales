// Package httpx holds HTTP plumbing shared by all handlers: the response
// envelope, JSON decoding with limits, error mapping, and middleware.
package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
)

const maxBodyBytes = 1 << 20 // 1 MiB, more than any request body here needs.

type ctxKey int

const requestIDKey ctxKey = iota

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestIDFrom returns the request ID set by the RequestID middleware.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// JSON writes a success body with the given status. Single resources use
// {"data": ...}; lists use ListBody.
func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Data writes {"data": v}.
func Data(w http.ResponseWriter, status int, v any) {
	JSON(w, status, map[string]any{"data": v})
}

// ListBody is the envelope for paginated lists.
type ListBody struct {
	Data  any `json:"data"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// Error writes the public error envelope:
//
//	{"error": {"code": "...", "message": "...", "requestId": "...", ...}}
//
// Unknown (non-apperr) errors become a generic 500; the cause is logged with
// the request ID and is not sent to the client.
func Error(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	var appErr *apperr.Error
	if !errors.As(err, &appErr) {
		logger.ErrorContext(r.Context(), "unhandled error", "error", err, "request_id", RequestIDFrom(r.Context()))
		appErr = apperr.Internal()
	}

	body := map[string]any{
		"code":      appErr.Code,
		"message":   appErr.Message,
		"requestId": RequestIDFrom(r.Context()),
	}
	if appErr.Fields != nil {
		body["fields"] = appErr.Fields
	}
	for k, v := range appErr.Extra {
		body[k] = v
	}
	JSON(w, appErr.Status, map[string]any{"error": body})
}

// DecodeJSON decodes exactly one JSON object into dst. Unknown fields are
// rejected so typos and attempts to set server-owned fields fail loudly.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) *apperr.Error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return &apperr.Error{Status: http.StatusRequestEntityTooLarge, Code: "PAYLOAD_TOO_LARGE", Message: "request body is too large"}
		}
		return apperr.BadRequest("INVALID_JSON", "request body must be a valid JSON object with known fields")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return apperr.BadRequest("INVALID_JSON", "request body must contain a single JSON value")
	}
	return nil
}

// PathID parses a positive integer path value.
func PathID(r *http.Request, name string) (int, *apperr.Error) {
	id, err := strconv.Atoi(r.PathValue(name))
	if err != nil || id <= 0 {
		return 0, apperr.Validation(map[string][]string{name: {"must be a positive integer"}})
	}
	return id, nil
}

// RequestID assigns an ID to every request (reusing a safe inbound
// X-Request-ID) and echoes it in the response header.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !validRequestID.MatchString(id) {
			buf := make([]byte, 8)
			_, _ = rand.Read(buf)
			id = hex.EncodeToString(buf)
		}
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Recover turns handler panics into a generic 500 instead of a dropped connection.
func Recover(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.ErrorContext(r.Context(), "panic recovered", "panic", rec, "request_id", RequestIDFrom(r.Context()))
				Error(w, r, logger, apperr.Internal())
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// Timeout bounds each request's context, so a stuck DB call cannot hold a connection forever.
func Timeout(d time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// AccessLog logs method, route path, status, and latency. Bodies, query strings,
// and headers are not logged to avoid leaking customer data.
func AccessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.InfoContext(r.Context(), "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", RequestIDFrom(r.Context()),
		)
	})
}

const (
	defaultPageLimit = 20
	maxPageLimit     = 100
)

// PageParams parses ?page= and ?limit= with defaults (1, 20) and a max limit of 100.
func PageParams(r *http.Request) (page, limit int, err *apperr.Error) {
	page, limit = 1, defaultPageLimit
	fields := map[string][]string{}
	if v := r.URL.Query().Get("page"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil || n < 1 {
			fields["page"] = []string{"must be a positive integer"}
		} else {
			page = n
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil || n < 1 || n > maxPageLimit {
			fields["limit"] = []string{"must be an integer between 1 and 100"}
		} else {
			limit = n
		}
	}
	if len(fields) > 0 {
		return 0, 0, apperr.Validation(fields)
	}
	return page, limit, nil
}
