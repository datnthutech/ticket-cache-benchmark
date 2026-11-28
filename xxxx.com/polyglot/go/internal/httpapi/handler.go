package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"ticketbench/internal/ticket"
)

// DetailService is the core service (ticket.Service).
type DetailService interface {
	GetDetail(ctx context.Context, ticketID, detailID int64) (*ticket.TicketDetail, error)
}

// resultMessage mirrors Java ResultMessage<T>(code, message, data, timestamp).
type resultMessage struct {
	Code      int                  `json:"code"`
	Message   string               `json:"message"`
	Data      any                  `json:"data"`
	Timestamp ticket.LocalDateTime `json:"timestamp"`
}

// NewRouter: GET /ticket/{ticketId}/detail-v2/{detailId} (instrumented) and GET /metrics.
func NewRouter(svc DetailService, m *Metrics, gatherer prometheus.Gatherer) http.Handler {
	mux := http.NewServeMux()
	h := &detailHandler{svc: svc}
	mux.HandleFunc("GET "+detailRoute, func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		status := h.serve(w, r)
		m.observe(status, time.Since(start))
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(gatherer, promhttp.HandlerOpts{}))
	return mux
}

type detailHandler struct {
	svc DetailService
}

// serve writes the response and returns the HTTP status for the metrics middleware.
func (h *detailHandler) serve(w http.ResponseWriter, r *http.Request) int {
	ticketID, ok := parseID(r, "ticketId")
	if !ok {
		return writeError(w, http.StatusBadRequest, "Invalid value for 'ticketId': "+r.PathValue("ticketId"))
	}
	detailID, ok := parseID(r, "detailId")
	if !ok {
		return writeError(w, http.StatusBadRequest, "Invalid value for 'detailId': "+r.PathValue("detailId"))
	}

	d, err := h.svc.GetDetail(r.Context(), ticketID, detailID)
	if err != nil {
		slog.Error("get ticket detail failed", "ticketId", ticketID, "detailId", detailID, "err", err)
		return writeError(w, http.StatusInternalServerError, "Internal Server Error")
	}
	if d == nil {
		return writeError(w, http.StatusNotFound,
			"Ticket detail not found: ticketId="+strconv.FormatInt(ticketID, 10)+", detailId="+strconv.FormatInt(detailID, 10))
	}
	dto := ticket.ToDTO(d, time.Now())
	return writeJSON(w, http.StatusOK, resultMessage{Code: 200, Message: "success", Data: &dto, Timestamp: ticket.LocalDateTime(time.Now())})
}

func parseID(r *http.Request, name string) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return v, err == nil
}

func writeError(w http.ResponseWriter, status int, msg string) int {
	return writeJSON(w, status, resultMessage{Code: status, Message: msg, Timestamp: ticket.LocalDateTime(time.Now())})
}

// writeJSON writes compact JSON (no trailing newline, no HTML escaping — like Jackson).
func writeJSON(w http.ResponseWriter, status int, v any) int {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		slog.Error("encode response failed", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return http.StatusInternalServerError
	}
	body := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	hdr := w.Header()
	hdr.Set("Content-Type", "application/json")
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
	return status
}
