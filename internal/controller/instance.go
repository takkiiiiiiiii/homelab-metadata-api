package controller

import (
	"net/http"

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/dto"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/usecase"
)

func instanceRoutes(s *usecase.Service, on func(string, handler)) {
	on("GET /api/v1/instances", listing(s.Instances, dto.FromInstance))
	on("GET /api/v1/instances/{id}", func(w http.ResponseWriter, r *http.Request) error {
		id, e := usecase.UUID(r.PathValue("id"))
		if e != nil {
			return e
		}
		v, e := s.Instance(r.Context(), id)
		if e != nil {
			return e
		}
		return send(w, 200, dto.FromInstance(v))
	})
	on("PUT /api/v1/instances/{id}", func(w http.ResponseWriter, r *http.Request) error {
		var v dto.PutInstance
		if e := decode(w, r, &v); e != nil {
			return e
		}
		inst, created, e := s.Put(r.Context(), v.Entity(r.PathValue("id")), v.MetadataToken)
		if e != nil {
			return e
		}
		status := 200
		if created {
			status = 201
		}
		return send(w, status, dto.FromInstance(inst))
	})
	on("DELETE /api/v1/instances/{id}", func(w http.ResponseWriter, r *http.Request) error {
		id, e := usecase.UUID(r.PathValue("id"))
		if e != nil {
			return e
		}
		if e = s.DeleteInstance(r.Context(), id); e != nil {
			return e
		}
		w.WriteHeader(204)
		return nil
	})
}
