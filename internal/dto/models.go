package dto

import "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"

type Hypervisor struct {
	ID           uint64  `json:"id"`
	Name         string  `json:"name"`
	ManagementIP string  `json:"management_ip"`
	Description  *string `json:"description"`
}

type Network struct {
	ID          uint64   `json:"id"`
	Name        string   `json:"name"`
	CIDR        string   `json:"cidr"`
	Gateway     string   `json:"gateway"`
	Nameservers []string `json:"nameservers"`
	DHCPStart   *string  `json:"dhcp_start"`
	DHCPEnd     *string  `json:"dhcp_end"`
	Description *string  `json:"description"`
}

type IP struct {
	ID          uint64  `json:"id"`
	NetworkID   uint64  `json:"network_id"`
	InterfaceID *uint64 `json:"interface_id"`
	IPAddress   string  `json:"ip_address"`
	Description *string `json:"description"`
}

type SSHKey struct {
	ID        uint64 `json:"id"`
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
}

type NIC struct {
	Name        string   `json:"name"`
	NetworkID   uint64   `json:"network_id"`
	MACAddress  string   `json:"mac_address"`
	IPAddresses []string `json:"ip_addresses"`
}

type Cloud struct {
	Username      string   `json:"username"`
	Timezone      string   `json:"timezone"`
	SSHPwauth     bool     `json:"ssh_pwauth"`
	DisableRoot   bool     `json:"disable_root"`
	SudoNopasswd  bool     `json:"sudo_nopasswd"`
	PackageUpdate bool     `json:"package_update"`
	Packages      []string `json:"packages"`
	VendorData    *string  `json:"vendor_data"`
}

type Instance struct {
	ID                string   `json:"id"`
	Hostname          string   `json:"hostname"`
	HypervisorID      uint64   `json:"hypervisor_id"`
	Role              string   `json:"role"`
	Environment       string   `json:"environment"`
	Description       *string  `json:"description"`
	NetworkInterfaces []NIC    `json:"network_interfaces"`
	SSHKeyIDs         []uint64 `json:"ssh_key_ids"`
	CloudConfig       Cloud    `json:"cloud_config"`
}

type KeyInput struct {
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
}

type PutInstance struct {
	InstanceFields
	MetadataToken string `json:"metadata_token"`
}

type InstanceFields struct {
	Hostname          string   `json:"hostname"`
	HypervisorID      uint64   `json:"hypervisor_id"`
	Role              string   `json:"role"`
	Environment       string   `json:"environment"`
	Description       *string  `json:"description"`
	NetworkInterfaces []NIC    `json:"network_interfaces"`
	SSHKeyIDs         []uint64 `json:"ssh_key_ids"`
	CloudConfig       Cloud    `json:"cloud_config"`
}

func (d InstanceFields) Entity(id string) domain.Instance {
	nics := make([]domain.NIC, len(d.NetworkInterfaces))
	for i, n := range d.NetworkInterfaces {
		nics[i] = domain.NIC(n)
	}
	return domain.Instance{ID: id, Hostname: d.Hostname, HypervisorID: d.HypervisorID, Role: d.Role, Environment: d.Environment, Description: d.Description, NetworkInterfaces: nics, SSHKeyIDs: d.SSHKeyIDs, CloudConfig: domain.Cloud(d.CloudConfig)}
}

func FromInstance(d domain.Instance) Instance {
	nics := make([]NIC, len(d.NetworkInterfaces))
	for i, n := range d.NetworkInterfaces {
		nics[i] = NIC(n)
	}
	return Instance{ID: d.ID, Hostname: d.Hostname, HypervisorID: d.HypervisorID, Role: d.Role, Environment: d.Environment, Description: d.Description, NetworkInterfaces: nics, SSHKeyIDs: d.SSHKeyIDs, CloudConfig: Cloud(d.CloudConfig)}
}
