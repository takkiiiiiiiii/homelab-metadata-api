package controller

import (
	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/dto"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/usecase"
)

func catalogRoutes(s *usecase.Service, on func(string, handler)) {
	hyper := func(v d.Hypervisor) dto.Hypervisor { return dto.Hypervisor(v) }
	network := func(v d.Network) dto.Network { return dto.Network(v) }
	key := func(v d.SSHKey) dto.SSHKey { return dto.SSHKey(v) }
	on("GET /api/v1/hypervisors", listing(s.Hypervisors, hyper))
	on("GET /api/v1/hypervisors/{id}", item(s.Hypervisor, hyper))
	on("GET /api/v1/networks", listing(s.Networks, network))
	on("GET /api/v1/networks/{id}", item(s.Network, network))
	on("GET /api/v1/networks/{id}/ip-addresses", item(s.IPs, func(rows []d.IP) []dto.IP {
		v := make([]dto.IP, len(rows))
		for i, row := range rows {
			v[i] = dto.IP(row)
		}
		return v
	}))
	on("GET /api/v1/ssh-keys", listing(s.Keys, key))
	on("GET /api/v1/ssh-keys/{id}", item(s.Key, key))
}
