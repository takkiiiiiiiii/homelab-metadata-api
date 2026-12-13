package domain

type Hypervisor struct {
	ID           uint64
	Name         string
	ManagementIP string
	Description  *string
}

type Network struct {
	ID          uint64
	Name        string
	CIDR        string
	Gateway     string
	Nameservers []string
	DHCPStart   *string
	DHCPEnd     *string
	Description *string
}

type IP struct {
	ID          uint64
	NetworkID   uint64
	InterfaceID *uint64
	IPAddress   string
	Description *string
}

type SSHKey struct {
	ID        uint64
	Name      string
	PublicKey string
}

type NIC struct {
	Name        string
	NetworkID   uint64
	MACAddress  string
	IPAddresses []string
}

type Cloud struct {
	Username      string
	Timezone      string
	SSHPwauth     bool
	DisableRoot   bool
	SudoNopasswd  bool
	PackageUpdate bool
	Packages      []string
	VendorData    *string
}

type Instance struct {
	ID                string
	Hostname          string
	HypervisorID      uint64
	Role              string
	Environment       string
	Description       *string
	NetworkInterfaces []NIC
	SSHKeyIDs         []uint64
	CloudConfig       Cloud
	TokenHash         [32]byte
}
