package usecase

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/config"
	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
)

type Service struct {
	instances d.InstanceRepository
	hosts     d.HypervisorRepository
	networks  d.NetworkRepository
	keys      d.SSHKeyRepository
	reserved  []config.Range
}

func New(i d.InstanceRepository, h d.HypervisorRepository, n d.NetworkRepository, k d.SSHKeyRepository, r []config.Range) *Service {
	return &Service{i, h, n, k, r}
}

func (s *Service) Instances(c context.Context) ([]d.Instance, error) { return s.instances.Instances(c) }
func (s *Service) Instance(c context.Context, id string) (d.Instance, error) {
	return s.instances.Instance(c, id)
}

func (s *Service) DeleteInstance(c context.Context, id string) error {
	return s.instances.DeleteInstance(c, id)
}

func (s *Service) Hypervisors(c context.Context) ([]d.Hypervisor, error) {
	return s.hosts.Hypervisors(c)
}

func (s *Service) Hypervisor(c context.Context, id uint64) (d.Hypervisor, error) {
	return s.hosts.Hypervisor(c, id)
}

func (s *Service) Networks(c context.Context) ([]d.Network, error) { return s.networks.Networks(c) }
func (s *Service) Network(c context.Context, id uint64) (d.Network, error) {
	return s.networks.Network(c, id)
}

func (s *Service) IPs(c context.Context, id uint64) ([]d.IP, error) {
	if _, e := s.Network(c, id); e != nil {
		return nil, e
	}
	return s.networks.IPs(c, id)
}

func (s *Service) Keys(c context.Context) ([]d.SSHKey, error)         { return s.keys.Keys(c) }
func (s *Service) Key(c context.Context, id uint64) (d.SSHKey, error) { return s.keys.Key(c, id) }
func (s *Service) DeleteKey(c context.Context, id uint64) error       { return s.keys.DeleteKey(c, id) }
func UUID(raw string) (string, error) {
	id, e := uuid.Parse(raw)
	if e != nil || len(raw) != 36 {
		return "", d.ErrInvalid
	}
	return id.String(), nil
}

var host = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var nicName = regexp.MustCompile("^[A-Za-z0-9_-]{1,32}$")
var username = regexp.MustCompile("^[a-z_][a-z0-9_-]{0,31}$")
var tokenFormat = regexp.MustCompile("^[A-Za-z0-9_-]{32,128}$")

func field(name string) error { return fmt.Errorf("%w: %s", d.ErrInvalid, name) }
func validText(v string, max int) bool {
	return strings.TrimSpace(v) != "" && utf8.RuneCountInString(v) <= max
}

func (s *Service) CreateKey(c context.Context, name, pub string) (d.SSHKey, error) {
	pub = strings.TrimSpace(pub)
	key, _, opts, rest, e := ssh.ParseAuthorizedKey([]byte(pub))
	if !validText(name, 100) || e != nil || len(opts) > 0 || len(rest) > 0 || strings.ContainsAny(pub, "\r\n") || len(pub) > 65535 {
		return d.SSHKey{}, field("public_key or name")
	}
	if key.Type() != strings.Fields(pub)[0] || len(key.Type()) > 32 {
		return d.SSHKey{}, field("public_key")
	}
	return s.keys.CreateKey(c, name, key.Type(), pub, sha256.Sum256(key.Marshal()))
}

func (s *Service) Put(c context.Context, v d.Instance, token string) (d.Instance, bool, error) {
	id, e := UUID(v.ID)
	if e != nil {
		return v, false, e
	}
	v.ID = id
	if !host.MatchString(v.Hostname) || !validText(v.Role, 63) || !validText(v.Environment, 32) || v.HypervisorID == 0 || v.Description != nil && utf8.RuneCountInString(*v.Description) > 255 {
		return v, false, field("instance fields")
	}
	if !tokenFormat.MatchString(token) {
		return v, false, field("metadata_token")
	}
	v.TokenHash = sha256.Sum256([]byte(token))
	cc := v.CloudConfig
	if !username.MatchString(cc.Username) || cc.Username == "root" || !validText(cc.Timezone, 64) || cc.Timezone == "Local" || cc.VendorData != nil && len(*cc.VendorData) > 65535 {
		return v, false, field("cloud_config")
	}
	if _, e = time.LoadLocation(cc.Timezone); e != nil {
		return v, false, field("timezone")
	}
	if cc.Packages == nil || v.SSHKeyIDs == nil {
		return v, false, field("packages or ssh_key_ids")
	}
	for _, p := range cc.Packages {
		if strings.TrimSpace(p) == "" {
			return v, false, field("packages")
		}
	}
	if len(v.NetworkInterfaces) != 1 {
		return v, false, field("exactly one network interface required")
	}
	n := &v.NetworkInterfaces[0]
	mac, e := net.ParseMAC(n.MACAddress)
	if e != nil || len(mac) != 6 || !nicName.MatchString(n.Name) || n.NetworkID == 0 || len(n.IPAddresses) == 0 {
		return v, false, field("network_interfaces")
	}
	n.MACAddress = mac.String()
	if _, e = s.hosts.Hypervisor(c, v.HypervisorID); e != nil {
		return v, false, e
	}
	network, e := s.networks.Network(c, n.NetworkID)
	if e != nil {
		return v, false, e
	}
	if e = s.validateIPs(network, n.IPAddresses); e != nil {
		return v, false, e
	}
	slices.Sort(v.SSHKeyIDs)
	for i, id := range v.SSHKeyIDs {
		if id == 0 || i > 0 && id == v.SSHKeyIDs[i-1] {
			return v, false, field("ssh_key_ids")
		}
		if _, e = s.keys.Key(c, id); e != nil {
			return v, false, e
		}
	}
	created, e := s.instances.Put(c, v)
	return v, created, e
}

func (s *Service) validateIPs(n d.Network, ips []string) error {
	prefix, e := netip.ParsePrefix(n.CIDR)
	if e != nil || !prefix.Addr().Is4() || prefix.Bits() < 1 || prefix.Bits() > 30 {
		return fmt.Errorf("invalid stored network")
	}
	base := prefix.Masked().Addr().As4()
	last := base
	for i := prefix.Bits(); i < 32; i++ {
		last[i/8] |= 1 << (7 - i%8)
	}
	ranges := slices.Clone(s.reserved)
	if n.DHCPStart != nil && n.DHCPEnd != nil {
		lo, e := netip.ParseAddr(*n.DHCPStart)
		if e != nil {
			return e
		}
		hi, e := netip.ParseAddr(*n.DHCPEnd)
		if e != nil {
			return e
		}
		ranges = append(ranges, config.Range{Start: lo, End: hi})
	}
	seen := map[netip.Addr]bool{}
	for _, raw := range ips {
		ip, e := netip.ParseAddr(raw)
		if e != nil || !ip.Is4() || seen[ip] {
			return field("ip_addresses")
		}
		seen[ip] = true
		if !prefix.Contains(ip) || ip.As4() == base || ip.As4() == last || ip.String() == n.Gateway {
			return d.ErrNetwork
		}
		for _, r := range ranges {
			if !ip.Less(r.Start) && !r.End.Less(ip) {
				return d.ErrNetwork
			}
		}
	}
	slices.SortFunc(ips, func(a, b string) int { return netip.MustParseAddr(a).Compare(netip.MustParseAddr(b)) })
	return nil
}
