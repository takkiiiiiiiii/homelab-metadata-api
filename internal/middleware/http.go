package middleware

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/dto"
)

func Error(w http.ResponseWriter, status int, p dto.Problem) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if e := json.NewEncoder(w).Encode(dto.Error{Error: p}); e != nil {
		slog.Warn("response write failed")
	}
}

func Auth(token string, next http.Handler) http.Handler {
	expected := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, value, ok := strings.Cut(r.Header.Get("Authorization"), " ")
		actual := sha256.Sum256([]byte(value))
		if !ok || !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare(expected[:], actual[:]) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			Error(w, 401, dto.Problem{Code: "UNAUTHORIZED", Message: "Bearer token required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) WriteHeader(n int) {
	if w.status == 0 {
		w.status = n
		w.ResponseWriter.WriteHeader(n)
	}
}

func (w *recorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}

func Observe(next http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(base http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := uuid.NewString()
		w := &recorder{ResponseWriter: base}
		w.Header().Set("X-Request-ID", id)
		seed := strings.HasPrefix(r.URL.Path, "/nocloud/")
		if seed {
			w.Header().Set("Cache-Control", "no-store")
		}
		defer func() {
			if recover() != nil {
				log.Error("request panic", "request_id", id)
				if w.status == 0 {
					if seed {
						http.Error(w, "internal error", 500)
					} else {
						Error(w, 500, dto.Problem{Code: "INTERNAL_ERROR", Message: "Internal error"})
					}
				}
			}
			route := r.Pattern
			if seed {
				route = "/nocloud/{id}/{token}/{file}"
			}
			status := w.status
			if status == 0 {
				status = 200
			}
			log.Info("request", "request_id", id, "method", r.Method, "route", route, "status", status, "duration", time.Since(start))
		}()
		next.ServeHTTP(w, r)
	})
}
