package controller

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
)

func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{{d.ErrInvalid, 400, "INVALID_REQUEST"}, {d.ErrMissing, 404, "NOT_FOUND"}, {d.IPConflict{Address: "192.168.100.15"}, 409, "IP_ADDRESS_CONFLICT"}, {d.ErrNetwork, 422, "INVALID_NETWORK"}, {d.ErrUnavailable, 503, "UNAVAILABLE"}, {errors.New("private database detail"), 500, "INTERNAL_ERROR"}} {
		w := httptest.NewRecorder()
		failure(w, tc.err)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) || strings.Contains(w.Body.String(), "private database detail") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestProtectedRoutes(t *testing.T) {
	var logs bytes.Buffer
	h := Router(nil, "management-secret", func(context.Context) error { return errors.New("offline") }, slog.New(slog.NewJSONHandler(&logs, nil)))
	for _, tc := range []struct {
		path, method, body string
		auth               bool
		status             int
	}{{"/healthz", "GET", "", false, 200}, {"/readyz", "GET", "", false, 503}, {"/api/v1/instances", "GET", "", false, 401}, {"/api/v1/instances", "PATCH", "", true, 405}, {"/api/v1/unknown", "GET", "", true, 404}, {"/api/v1/instances/bad", "PUT", "{}", true, 400}, {"/api/v1/ssh-keys", "POST", `{"public_key":"` + strings.Repeat("a", 1<<20) + `"}`, true, 413}, {"/api/v1/instances/bad", "PUT", `{"cloud_config":{"username":"test"}}`, true, 400}, {"/nocloud/bad/secret-value/meta-data", "GET", "", false, 404}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		if tc.auth {
			r.Header.Set("Authorization", "Bearer management-secret")
		}
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(tc.path, w.Code, w.Body.String())
		}
	}
	if strings.Contains(logs.String(), "secret") {
		t.Fatal("sensitive value logged")
	}
}
