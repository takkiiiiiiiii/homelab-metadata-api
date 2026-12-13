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

type writeFile struct {
	Path        string `yaml:"path"`
	Owner       string `yaml:"owner"`
	Permissions string `yaml:"permissions"`
	Content     string `yaml:"content"`
}

type cloud struct {
	Hostname      string      `yaml:"hostname"`
	Timezone      string      `yaml:"timezone"`
	Users         []user      `yaml:"users"`
	SSHPwauth     bool        `yaml:"ssh_pwauth"`
	DisableRoot   bool        `yaml:"disable_root"`
	PackageUpdate bool        `yaml:"package_update"`
	Packages      []string    `yaml:"packages,omitempty"`
	WriteFiles    []writeFile `yaml:"write_files"`
}

func User(v d.Instance, keys []string) ([]byte, error) {
	c := v.CloudConfig
	u := user{Name: c.Username, Groups: []string{"sudo"}, Shell: "/bin/bash", Keys: keys}
	if c.SudoNopasswd {
		u.Sudo = "ALL=(ALL) NOPASSWD:ALL"
	}
	data, e := yaml.Marshal(cloud{
		Hostname:      v.Hostname,
		Timezone:      c.Timezone,
		Users:         []user{u},
		SSHPwauth:     c.SSHPwauth,
		DisableRoot:   c.DisableRoot,
		PackageUpdate: c.PackageUpdate,
		Packages:      c.Packages,
		WriteFiles: []writeFile{{
			Path:        "/etc/cloud/cloud.cfg.d/99-homelab-cache.cfg",
			Owner:       "root:root",
			Permissions: "0644",
			Content:     "manual_cache_clean: true\n",
		}},
	})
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

func Network(nic d.NIC, network d.Network) ([]byte, error) {
	prefix, err := netip.ParsePrefix(network.CIDR)
	if err != nil {
		return nil, err
	}
	eth := ethernet{Match: match{nic.MACAddress}, Routes: []route{{"default", network.Gateway}}, Nameservers: dns{network.Nameservers}}
	for _, ip := range nic.IPAddresses {
		eth.Addresses = append(eth.Addresses, ip+"/"+strconv.Itoa(prefix.Bits()))
	}
	return yaml.Marshal(networkConfig{Version: 2, Ethernets: map[string]ethernet{nic.Name: eth}})
}
