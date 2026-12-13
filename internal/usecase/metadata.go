package usecase

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"

	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/nocloud"
)

func (s *Service) Metadata(c context.Context, raw, token, file string) ([]byte, error) {
	id, e := UUID(raw)
	if e != nil || !tokenFormat.MatchString(token) {
		return nil, d.ErrMissing
	}
	v, e := s.instances.Instance(c, id)
	if e != nil {
		return nil, e
	}
	actual := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(v.TokenHash[:], actual[:]) != 1 {
		return nil, d.ErrMissing
	}
	switch file {
	case "meta-data":
		return nocloud.Meta(v)
	case "vendor-data":
		if v.CloudConfig.VendorData == nil {
			return nil, nil
		}
		return []byte(*v.CloudConfig.VendorData), nil
	case "user-data":
		keys := make([]string, 0, len(v.SSHKeyIDs))
		for _, id := range v.SSHKeyIDs {
			k, e := s.keys.Key(c, id)
			if e != nil {
				return nil, e
			}
			keys = append(keys, k.PublicKey)
		}
		return nocloud.User(v, keys)
	case "network-config":
		if len(v.NetworkInterfaces) != 1 {
			return nil, d.ErrNetwork
		}
		nic := v.NetworkInterfaces[0]
		network, err := s.networks.Network(c, nic.NetworkID)
		if err != nil {
			return nil, err
		}
		return nocloud.Network(nic, network)
	default:
		return nil, d.ErrMissing
	}
}
