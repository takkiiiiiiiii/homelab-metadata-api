package controller

import (
	"net/http"

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/dto"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/usecase"
)

func sshKeyRoutes(s *usecase.Service, on func(string, handler)) {
	on("POST /api/v1/ssh-keys", func(w http.ResponseWriter, r *http.Request) error {
		var v dto.KeyInput
		if e := decode(w, r, &v); e != nil {
			return e
		}
		k, e := s.CreateKey(r.Context(), v.Name, v.PublicKey)
		if e != nil {
			return e
		}
		return send(w, 201, dto.SSHKey(k))
	})
	on("DELETE /api/v1/ssh-keys/{id}", func(w http.ResponseWriter, r *http.Request) error {
		id, e := numeric(r)
		if e != nil {
			return e
		}
		if e = s.DeleteKey(r.Context(), id); e != nil {
			return e
		}
		w.WriteHeader(204)
		return nil
	})
}
