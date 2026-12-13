package nocloud

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
)

func TestDocuments(t *testing.T) {
	v := d.Instance{ID: "123", Hostname: "dns01", CloudConfig: d.Cloud{Username: "operator", Packages: []string{"a: b"}}}
	raw, e := Meta(v)
	var meta metadata
	if e != nil || yaml.Unmarshal(raw, &meta) != nil || meta.ID != v.ID || meta.Hostname != v.Hostname {
		t.Fatal(string(raw), e)
	}
	for _, sudo := range []bool{true, false} {
		v.CloudConfig.SudoNopasswd = sudo
		raw, e = User(v, []string{"public"})
		var doc cloud
		if e != nil || !strings.HasPrefix(string(raw), "#cloud-config\n") || yaml.Unmarshal(raw, &doc) != nil || len(doc.Users) != 1 || (doc.Users[0].Sudo != "") != sudo || doc.Packages[0] != "a: b" {
			t.Fatal(string(raw), e)
		}
	}
	raw, e = Network([]d.NIC{{Name: "nic0", NetworkID: 1, MACAddress: "52:54:00:00:01:01", IPAddresses: []string{"192.168.100.11"}}}, map[uint64]d.Network{1: {CIDR: "192.168.100.0/24", Gateway: "192.168.100.1", Nameservers: []string{"8.8.8.8"}}})
	var parsed networkConfig
	if e != nil || yaml.Unmarshal(raw, &parsed) != nil || parsed.Version != 2 || parsed.Ethernets["nic0"].Addresses[0] != "192.168.100.11/24" {
		t.Fatal(string(raw), e)
	}
}
