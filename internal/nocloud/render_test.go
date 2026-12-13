package nocloud

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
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
	raw, e = Network(d.NIC{Name: "nic0", NetworkID: 1, MACAddress: "52:54:00:00:01:01", IPAddresses: []string{"192.168.100.11"}}, d.Network{CIDR: "192.168.100.0/24", Gateway: "192.168.100.1", Nameservers: []string{"8.8.8.8"}})
	var parsed networkConfig
	if e != nil || yaml.Unmarshal(raw, &parsed) != nil || parsed.Version != 2 || parsed.Ethernets["nic0"].Addresses[0] != "192.168.100.11/24" {
		t.Fatal(string(raw), e)
	}
}

func TestUserPackages(t *testing.T) {
	for _, tc := range []struct {
		name     string
		packages []string
	}{
		{"nil", nil},
		{"empty", []string{}},
		{"populated", []string{"bind9", "bind9-utils"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keys := []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBsDLrMcrdWHvMCmGHAUI0E/7YzxG7p2Z46ZAIjxJX6D operator"}
			cfg := d.Cloud{Username: "operator", Timezone: "Asia/Tokyo", DisableRoot: true, SudoNopasswd: true, PackageUpdate: true, Packages: tc.packages}
			raw, err := User(d.Instance{Hostname: "dns01", CloudConfig: cfg}, keys)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(raw), "#cloud-config\n") {
				t.Fatal("missing cloud-config header")
			}
			var fields map[string]yaml.Node
			if err := yaml.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			packages, present := fields["packages"]
			if present != (len(tc.packages) > 0) {
				t.Fatalf("unexpected packages key presence: %t", present)
			}
			if present {
				var names []string
				if err := packages.Decode(&names); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(names, tc.packages) {
					t.Fatalf("packages = %q, want %q", names, tc.packages)
				}
			}

			var doc cloud
			if err := yaml.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			wantUser := user{Name: "operator", Groups: []string{"sudo"}, Shell: "/bin/bash", Sudo: "ALL=(ALL) NOPASSWD:ALL", Keys: keys}
			if doc.Hostname != "dns01" || doc.Timezone != cfg.Timezone || !doc.DisableRoot || !doc.PackageUpdate || doc.SSHPwauth || !reflect.DeepEqual(doc.Users, []user{wantUser}) {
				t.Fatalf("unexpected user-data: %s", raw)
			}

			t.Run("schema", func(t *testing.T) {
				cli, err := exec.LookPath("cloud-init")
				if err != nil {
					t.Skip("cloud-init CLI unavailable")
				}
				path := filepath.Join(t.TempDir(), "user-data")
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command(cli, "schema", "--config-file", path).CombinedOutput(); err != nil {
					t.Fatalf("cloud-init schema: %v\n%s", err, out)
				}
			})
		})
	}
}

func TestUserWritesCacheConfig(t *testing.T) {
	raw, err := User(d.Instance{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Decode scalar types as well as values: cloud-init expects a quoted mode.
	var doc struct {
		Files []map[string]any `yaml:"write_files"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"path":        "/etc/cloud/cloud.cfg.d/99-homelab-cache.cfg",
		"owner":       "root:root",
		"permissions": "0644",
		"content":     "manual_cache_clean: true\n",
	}
	if !reflect.DeepEqual(doc.Files, []map[string]any{want}) {
		t.Fatalf("write_files = %#v, want [%#v]", doc.Files, want)
	}
}
