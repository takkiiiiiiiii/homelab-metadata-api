package controller

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/dto"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/middleware"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/usecase"
)

type Ping func(context.Context) error
type handler func(http.ResponseWriter, *http.Request) error
type problem struct {
	status    int
	code, msg string
}

func (p problem) Error() string { return p.msg }
func failure(w http.ResponseWriter, e error) {
	p := dto.Problem{Code: "INTERNAL_ERROR", Message: "Internal error"}
	status := 500
	var conflict d.IPConflict
	var direct problem
	switch {
	case errors.As(e, &direct):
		status, p.Code, p.Message = direct.status, direct.code, direct.msg
	case errors.As(e, &conflict):
		status, p.Code, p.Message = 409, "IP_ADDRESS_CONFLICT", conflict.Error()
		p.Details = map[string]string{"ip_address": conflict.Address}
	case errors.Is(e, d.ErrInvalid):
		status, p.Code, p.Message = 400, "INVALID_REQUEST", e.Error()
	case errors.Is(e, d.ErrNetwork):
		status, p.Code, p.Message = 422, "INVALID_NETWORK", d.ErrNetwork.Error()
	case errors.Is(e, d.ErrMissing):
		status, p.Code, p.Message = 404, "NOT_FOUND", d.ErrMissing.Error()
	case errors.Is(e, d.ErrConflict):
		status, p.Code, p.Message = 409, "CONFLICT", d.ErrConflict.Error()
	case errors.Is(e, d.ErrUnavailable):
		status, p.Code, p.Message = 503, "UNAVAILABLE", d.ErrUnavailable.Error()
	}
	middleware.Error(w, status, p)
}

func endpoint(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if e := h(w, r); e != nil {
			failure(w, e)
		}
	}
}

func send(w http.ResponseWriter, status int, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, e = w.Write(b); e != nil {
		slog.Warn("response write failed", "request_id", w.Header().Get("X-Request-ID"))
	}
	return nil
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	typ, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || typ != "application/json" {
		return problem{415, "UNSUPPORTED_MEDIA_TYPE", "Expected application/json"}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	e = dec.Decode(v)
	if e == nil {
		e = dec.Decode(new(any))
		if e == io.EOF {
			return nil
		}
	}
	var limit *http.MaxBytesError
	if errors.As(e, &limit) {
		return problem{413, "BODY_TOO_LARGE", "Request exceeds 1 MiB"}
	}
	return d.ErrInvalid
}

func numeric(r *http.Request) (uint64, error) {
	n, e := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if e != nil || n == 0 {
		return 0, d.ErrInvalid
	}
	return n, nil
}

func listing[T, U any](fetch func(context.Context) ([]T, error), convert func(T) U) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		rows, e := fetch(r.Context())
		if e != nil {
			return e
		}
		v := make([]U, len(rows))
		for i, row := range rows {
			v[i] = convert(row)
		}
		return send(w, 200, v)
	}
}

func item[T, U any](fetch func(context.Context, uint64) (T, error), convert func(T) U) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, e := numeric(r)
		if e != nil {
			return e
		}
		v, e := fetch(r.Context(), id)
		if e != nil {
			return e
		}
		return send(w, 200, convert(v))
	}
}

func Router(s *usecase.Service, token string, ping Ping, log *slog.Logger) http.Handler {
	root := http.NewServeMux()
	api := http.NewServeMux()
	on := func(pattern string, h handler) { api.HandleFunc(pattern, endpoint(h)) }
	catalogRoutes(s, on)
	sshKeyRoutes(s, on)
	instanceRoutes(s, on)
	root.Handle("/api/v1/", middleware.Auth(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := api.Handler(r)
		if pattern == "" {
			probe := r.Clone(r.Context())
			var allowed []string
			for _, method := range []string{"GET", "HEAD", "POST", "PUT", "DELETE"} {
				probe.Method = method
				if _, p := api.Handler(probe); p != "" {
					allowed = append(allowed, method)
				}
			}
			if len(allowed) > 0 {
				w.Header().Set("Allow", strings.Join(allowed, ", "))
				failure(w, problem{405, "METHOD_NOT_ALLOWED", "Method not allowed"})
				return
			}
			failure(w, d.ErrMissing)
			return
		}
		api.ServeHTTP(w, r)
	})))
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { plain(w, 200, "ok\n") })
	root.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if ping(c) != nil {
			plain(w, 503, "unavailable\n")
			return
		}
		plain(w, 200, "ok\n")
	})
	root.HandleFunc("GET /nocloud/{id}/{token}/{file}", func(w http.ResponseWriter, r *http.Request) {
		data, e := s.Metadata(r.Context(), r.PathValue("id"), r.PathValue("token"), r.PathValue("file"))
		if e != nil {
			switch {
			case errors.Is(e, d.ErrNetwork):
				plain(w, 422, "Invalid network configuration: exactly one NIC is required\n")
			case errors.Is(e, d.ErrMissing):
				plain(w, 404, "Not found\n")
			case errors.Is(e, d.ErrUnavailable):
				plain(w, 503, "Unavailable\n")
			default:
				plain(w, 500, "Internal error\n")
			}
			return
		}
		plain(w, 200, string(data))
	})
	return middleware.Observe(root, log)
}

func plain(w http.ResponseWriter, code int, s string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	if _, e := io.WriteString(w, s); e != nil {
		slog.Warn("response write failed")
	}
}
