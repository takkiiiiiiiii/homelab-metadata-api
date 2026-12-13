package nocloud

import (
	"net/netip"
	"strconv"

	"gopkg.in/yaml.v3"

	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
)

type metadata struct {
	ID       string `yaml:"instance-id"`
	Hostname string `yaml:"local-hostname"`
}

func Meta(v d.Instance) ([]byte, error) { return yaml.Marshal(metadata{v.ID, v.Hostname}) }

type user struct {
	Name   string   `yaml:"name"`
	Groups []string `yaml:"groups"`
	Shell  string   `yaml:"shell"`
	Sudo   string   `yaml:"sudo,omitempty"`
	Keys   []string `yaml:"ssh_authorized_keys"`
}

type cloud struct {
	Hostname      string   `yaml:"hostname"`
	Timezone      string   `yaml:"timezone"`
	Users         []user   `yaml:"users"`
	SSHPwauth     bool     `yaml:"ssh_pwauth"`
	DisableRoot   bool     `yaml:"disable_root"`
	PackageUpdate bool     `yaml:"package_update"`
	Packages      []string `yaml:"packages"`
}

func User(v d.Instance, keys []string) ([]byte, error) {
	c := v.CloudConfig
	u := user{Name: c.Username, Groups: []string{"sudo"}, Shell: "/bin/bash", Keys: keys}
	if c.SudoNopasswd {
		u.Sudo = "ALL=(ALL) NOPASSWD:ALL"
	}
	data, e := yaml.Marshal(cloud{v.Hostname, c.Timezone, []user{u}, c.SSHPwauth, c.DisableRoot, c.PackageUpdate, c.Packages})
	if e != nil {
		return nil, e
	}
	return append([]byte("#cloud-config\n"), data...), nil
}

type route struct{ To, Via string }
type match struct {
	MAC string `yaml:"macaddress"`
}

type dns struct{ Addresses []string }
type ethernet struct {
	Match        match
	DHCP4, DHCP6 bool
	Addresses    []string
	Routes       []route
	Nameservers  dns
}

type networkConfig struct {
	Version   int
	Ethernets map[string]ethernet
}

func Network(nics []d.NIC, networks map[uint64]d.Network) ([]byte, error) {
	out := networkConfig{2, map[string]ethernet{}}
	for _, n := range nics {
		network := networks[n.NetworkID]
		prefix, e := netip.ParsePrefix(network.CIDR)
		if e != nil {
			return nil, e
		}
		eth := ethernet{Match: match{n.MACAddress}, Routes: []route{{"default", network.Gateway}}, Nameservers: dns{network.Nameservers}}
		for _, a := range n.IPAddresses {
			eth.Addresses = append(eth.Addresses, a+"/"+strconv.Itoa(prefix.Bits()))
		}
		out.Ethernets[n.Name] = eth
	}
	return yaml.Marshal(out)
}
