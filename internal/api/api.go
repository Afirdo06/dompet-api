// Package api memasang rute HTTP untuk Dompet dan menerjemahkan error layanan ke status HTTP.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/Afirdo06/dompet-api/internal/model"
	"github.com/Afirdo06/dompet-api/internal/service"
)

const (
	maxBodyBytes = 1 << 20 // 1 MiB
	defaultLimit = 20
	maxLimit     = 100
)

// API adalah handler HTTP.
type API struct {
	svc *service.Service
	log *slog.Logger
}

// New membuat API. log boleh nil.
func New(svc *service.Service, log *slog.Logger) *API {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &API{svc: svc, log: log}
}

// Handler mengembalikan seluruh rute lengkap dengan middleware.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("POST /transactions", a.create)
	mux.HandleFunc("GET /transactions", a.list)
	mux.HandleFunc("GET /transactions/{id}", a.get)
	mux.HandleFunc("PUT /transactions/{id}", a.update)
	mux.HandleFunc("DELETE /transactions/{id}", a.remove)
	mux.HandleFunc("GET /summary", a.summary)
	return a.recoverer(a.logging(mux))
}

// ---- handler ----

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var in model.Input
	if !decode(w, r, &in) {
		return
	}
	t, err := a.svc.Create(in)
	if err != nil {
		a.fail(w, err)
		return
	}
	w.Header().Set("Location", "/transactions/"+strconv.Itoa(t.ID))
	writeJSON(w, http.StatusCreated, t)
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	t, err := a.svc.Get(id)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *API) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in model.Input
	if !decode(w, r, &in) {
		return
	}
	t, err := a.svc.Update(id, in)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *API) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.svc.Delete(id); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	errs := map[string]string{}
	f := service.Filter{Category: q.Get("category"), Limit: defaultLimit}

	if v := q.Get("type"); v != "" {
		k := model.Kind(v)
		if k != model.Income && k != model.Expense {
			errs["type"] = `harus "income" atau "expense"`
		}
		f.Type = k
	}
	f.From = parseDateParam(q.Get("from"), "from", errs, false)
	f.To = parseDateParam(q.Get("to"), "to", errs, true)
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			errs["limit"] = fmt.Sprintf("harus angka 1 sampai %d", maxLimit)
		} else {
			f.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			errs["offset"] = "harus angka 0 atau lebih"
		} else {
			f.Offset = n
		}
	}
	if len(errs) > 0 {
		a.fail(w, &model.ValidationError{Fields: errs})
		return
	}

	items, total := a.svc.List(f)
	writeJSON(w, http.StatusOK, map[string]any{
		"data": items,
		"meta": map[string]int{"total": total, "limit": f.Limit, "offset": f.Offset},
	})
}

func (a *API) summary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	errs := map[string]string{}
	from := parseDateParam(q.Get("from"), "from", errs, false)
	to := parseDateParam(q.Get("to"), "to", errs, true)
	if len(errs) > 0 {
		a.fail(w, &model.ValidationError{Fields: errs})
		return
	}
	writeJSON(w, http.StatusOK, a.svc.Summarize(from, to))
}

// ---- util ----

// parseDateParam membaca parameter tanggal. Untuk batas atas (to), hasilnya awal hari
// berikutnya supaya tanggal "to" ikut terhitung.
func parseDateParam(v, name string, errs map[string]string, endOfDay bool) *time.Time {
	if v == "" {
		return nil
	}
	t, err := model.ParseDate(v)
	if err != nil {
		errs[name] = err.Error()
		return nil
	}
	if endOfDay {
		if _, e := time.Parse("2006-01-02", v); e == nil {
			t = t.AddDate(0, 0, 1)
		}
	}
	return &t
}

func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "bad_request", "ID harus berupa angka positif", nil)
		return 0, false
	}
	return id, true
}

// decode membaca body JSON dengan batas ukuran dan menolak kolom yang tidak dikenal.
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "body terlalu besar", nil)
		case errors.Is(err, io.EOF):
			writeError(w, http.StatusBadRequest, "bad_request", "body kosong", nil)
		default:
			writeError(w, http.StatusBadRequest, "bad_request", "JSON tidak valid: "+err.Error(), nil)
		}
		return false
	}
	if dec.More() {
		writeError(w, http.StatusBadRequest, "bad_request", "body hanya boleh berisi satu objek JSON", nil)
		return false
	}
	return true
}

func (a *API) fail(w http.ResponseWriter, err error) {
	var ve *model.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "data tidak valid", ve.Fields)
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error(), nil)
	case service.IsInsufficient(err):
		writeError(w, http.StatusConflict, "insufficient_balance", err.Error(), nil)
	default:
		a.log.Error("kesalahan tak terduga", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server", nil)
	}
}

type errorBody struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields,omitempty"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, msg string, fields map[string]string) {
	var b errorBody
	b.Error.Code, b.Error.Message, b.Error.Fields = code, msg, fields
	writeJSON(w, status, b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
