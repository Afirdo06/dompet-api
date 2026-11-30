package api

import (
	"net/http"
	"time"
)

// statusRecorder mencatat status HTTP yang ditulis handler supaya bisa dilog.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// logging mencatat metode, path, status, dan lama setiap permintaan.
func (a *API) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		a.log.Info("permintaan",
			"method", r.Method, "path", r.URL.Path, "status", rec.status,
			"durasi", time.Since(start).Round(time.Microsecond).String())
	})
}

// recoverer mengubah panic menjadi respons 500 supaya satu permintaan buruk tidak mematikan server.
func (a *API) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				a.log.Error("panic", "detail", rec, "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server", nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
