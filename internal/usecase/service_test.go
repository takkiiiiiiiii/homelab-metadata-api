package usecase

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/config"
	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
)

func TestIPv4Policy(t *testing.T) {
	lo, hi := "192.168.100.150", "192.168.100.191"
	n := d.Network{CIDR: "192.168.100.0/24", Gateway: "192.168.100.1", DHCPStart: &lo, DHCPEnd: &hi}
	s := Service{reserved: []config.Range{{Start: netip.MustParseAddr("192.168.100.200"), End: netip.MustParseAddr("192.168.100.219")}}}
	for _, ip := range []string{"192.168.100.0", "192.168.100.255", n.Gateway, lo, hi, "192.168.100.200", "192.168.100.219", "192.168.101.11", "::1"} {
		if s.validateIPs(n, []string{ip}) == nil {
			t.Errorf("accepted %s", ip)
		}
	}
	if e := s.validateIPs(n, []string{"192.168.100.11"}); e != nil {
		t.Fatal(e)
	}
}

type fakeStore struct {
	d.InstanceRepository
	d.SSHKeyRepository
	d.HypervisorRepository
	d.NetworkRepository
	saved d.Instance
}

func (f *fakeStore) Hypervisor(context.Context, uint64) (d.Hypervisor, error) {
	return d.Hypervisor{}, nil
}

func (f *fakeStore) Network(context.Context, uint64) (d.Network, error) {
	return d.Network{CIDR: "192.168.100.0/24", Gateway: "192.168.100.1"}, nil
}

func (f *fakeStore) Put(ctx context.Context, v d.Instance, validate func(d.Network) error) (bool, error) {
	network, err := f.Network(ctx, v.NetworkInterfaces[0].NetworkID)
	if err != nil {
		return false, err
	}
	if err := validate(network); err != nil {
		return false, err
	}
	created := f.saved.ID == ""
	f.saved = v
	return created, nil
}

func (f *fakeStore) Instance(_ context.Context, id string) (d.Instance, error) {
	if id != f.saved.ID {
		return d.Instance{}, d.ErrMissing
	}
	return f.saved, nil
}

func TestInstanceAndToken(t *testing.T) {
	f := new(fakeStore)
	s := New(f, f, f, f, nil)
	ctx := context.Background()
	token := strings.Repeat("a", 32)
	v := d.Instance{ID: "550e8400-e29b-41d4-a716-446655440000", Hostname: "dns01", Role: "dns", Environment: "home", HypervisorID: 1, SSHKeyIDs: []uint64{}, NetworkInterfaces: []d.NIC{{Name: "nic0", NetworkID: 1, MACAddress: "52-54-00-00-00-01", IPAddresses: []string{"192.168.100.11"}}}, CloudConfig: d.Cloud{Username: "tester", Timezone: "UTC", Packages: []string{}}}
	_, created, e := s.Put(ctx, v, token)
	if e != nil || !created || f.saved.TokenHash != sha256.Sum256([]byte(token)) || f.saved.NetworkInterfaces[0].MACAddress != "52:54:00:00:00:01" {
		t.Fatal(created, e)
	}
	_, created, e = s.Put(ctx, v, token)
	if e != nil || created {
		t.Fatal(created, e)
	}
	if _, e = s.Metadata(ctx, v.ID, strings.Repeat("b", 32), "meta-data"); e != d.ErrMissing {
		t.Fatal(e)
	}
	if b, e := s.Metadata(ctx, v.ID, token, "vendor-data"); e != nil || len(b) != 0 {
		t.Fatal(e)
	}
	v.NetworkInterfaces = append(v.NetworkInterfaces, v.NetworkInterfaces[0])
	if _, _, e = s.Put(ctx, v, token); !errors.Is(e, d.ErrInvalid) {
		t.Fatal("multiple NICs", e)
	}
	for _, invalid := range []string{"invalid", "ssh-ed25519 !!!", "-----BEGIN PRIVATE KEY-----"} {
		if _, e = s.CreateKey(ctx, "test", invalid); !errors.Is(e, d.ErrInvalid) {
			t.Fatal("key validation", e)
		}
	}
}
