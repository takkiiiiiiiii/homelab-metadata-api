package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"slices"

	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
)

// The hypervisor row serializes creates on the same host, including first PUTs
// for which there is no instance row to lock yet.
func (s *Store) Put(c context.Context, v d.Instance, validateNetwork func(d.Network) error) (bool, error) {
	tx, e := s.db.BeginTx(c, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return false, classify(e)
	}
	defer tx.Rollback()
	var locked uint64
	if e = tx.QueryRowContext(c, "SELECT id FROM hypervisors WHERE id=? FOR UPDATE", v.HypervisorID).Scan(&locked); e != nil {
		return false, classify(e)
	}
	// All PUTs lock the target hypervisor, target network, then instance.
	target, e := scanNetwork(tx.QueryRowContext(c, network+" WHERE id=? FOR UPDATE", v.NetworkInterfaces[0].NetworkID))
	if e != nil {
		return false, classify(e)
	}
	if e := validateNetwork(target); e != nil {
		return false, e
	}
	var id string
	e = tx.QueryRowContext(c, "SELECT id FROM instances WHERE id=? FOR UPDATE", v.ID).Scan(&id)
	create := errors.Is(e, sql.ErrNoRows)
	var old d.Instance
	if create {
		_, e = tx.ExecContext(c, "INSERT INTO instances(hostname,hypervisor_id,role,environment,description,metadata_token_hash,id) VALUES(?,?,?,?,?,?,?)", v.Hostname, v.HypervisorID, v.Role, v.Environment, v.Description, v.TokenHash[:], v.ID)
	} else if e == nil {
		old, e = load(c, tx, v.ID)
		if e != nil {
			return false, e
		}
		if old.Hostname != v.Hostname || old.HypervisorID != v.HypervisorID || old.Role != v.Role || old.Environment != v.Environment || !reflect.DeepEqual(old.Description, v.Description) || old.TokenHash != v.TokenHash {
			_, e = tx.ExecContext(c, "UPDATE instances SET hostname=?,hypervisor_id=?,role=?,environment=?,description=?,metadata_token_hash=? WHERE id=?", v.Hostname, v.HypervisorID, v.Role, v.Environment, v.Description, v.TokenHash[:], v.ID)
		}
	}
	if e != nil {
		return false, classify(e)
	}
	if !reflect.DeepEqual(old.NetworkInterfaces, v.NetworkInterfaces) {
		if e = syncNIC(c, tx, v.ID, v.NetworkInterfaces[0]); e != nil {
			return false, classify(e)
		}
	}
	for _, id := range old.SSHKeyIDs {
		if !slices.Contains(v.SSHKeyIDs, id) {
			if _, e = tx.ExecContext(c, "DELETE FROM instance_ssh_keys WHERE instance_id=? AND ssh_key_id=?", v.ID, id); e != nil {
				return false, classify(e)
			}
		}
	}
	for _, id := range v.SSHKeyIDs {
		if !slices.Contains(old.SSHKeyIDs, id) {
			if _, e = tx.ExecContext(c, "INSERT INTO instance_ssh_keys(instance_id,ssh_key_id) VALUES(?,?)", v.ID, id); e != nil {
				return false, classify(e)
			}
		}
	}
	if create || !reflect.DeepEqual(v.CloudConfig, old.CloudConfig) {
		cc := v.CloudConfig
		b, e := json.Marshal(cc.Packages)
		if e != nil {
			return false, e
		}
		stmt := "UPDATE cloud_configs SET username=?,timezone=?,ssh_pwauth=?,disable_root=?,sudo_nopasswd=?,package_update=?,packages=?,vendor_data=? WHERE instance_id=?"
		if create {
			stmt = "INSERT INTO cloud_configs(username,timezone,ssh_pwauth,disable_root,sudo_nopasswd,package_update,packages,vendor_data,instance_id) VALUES(?,?,?,?,?,?,?,?,?)"
		}
		if _, e = tx.ExecContext(c, stmt, cc.Username, cc.Timezone, cc.SSHPwauth, cc.DisableRoot, cc.SudoNopasswd, cc.PackageUpdate, b, cc.VendorData, v.ID); e != nil {
			return false, classify(e)
		}
	}
	return create, classify(tx.Commit())
}

type storedNIC struct {
	id, network uint64
	name        string
	mac         []byte
}

func syncNIC(c context.Context, tx *sql.Tx, id string, n d.NIC) error {
	mac, e := net.ParseMAC(n.MACAddress)
	if e != nil {
		return e
	}
	rows, e := list(c, tx, "SELECT id,network_id,name,mac_address FROM network_interfaces WHERE instance_id=? ORDER BY id", func(s scanner) (r storedNIC, e error) { e = s.Scan(&r.id, &r.network, &r.name, &r.mac); return }, id)
	if e != nil {
		return e
	}
	// Preserve the matching interface, even when replacing an older multi-NIC record.
	var keep storedNIC
	for _, r := range rows {
		if keep.id == 0 {
			keep = r
		}
		if r.name == n.Name || slices.Equal(r.mac, mac) {
			keep = r
			break
		}
	}
	for _, r := range rows {
		if r.id != keep.id {
			if _, e = tx.ExecContext(c, "DELETE FROM network_interfaces WHERE id=?", r.id); e != nil {
				return e
			}
		}
	}
	ips, e := list(c, tx, "SELECT INET_NTOA(ip_address) FROM ip_addresses WHERE interface_id=?", func(s scanner) (v string, e error) { e = s.Scan(&v); return }, keep.id)
	if e != nil {
		return e
	}
	for _, ip := range ips {
		if keep.network != n.NetworkID || !slices.Contains(n.IPAddresses, ip) {
			if _, e = tx.ExecContext(c, "DELETE FROM ip_addresses WHERE interface_id=? AND ip_address=INET_ATON(?)", keep.id, ip); e != nil {
				return e
			}
		}
	}
	if keep.id == 0 {
		r, e := tx.ExecContext(c, "INSERT INTO network_interfaces(instance_id,network_id,name,mac_address) VALUES(?,?,?,?)", id, n.NetworkID, n.Name, []byte(mac))
		if e != nil {
			return e
		}
		i, e := r.LastInsertId()
		if e != nil {
			return e
		}
		keep.id = uint64(i)
	} else if keep.network != n.NetworkID || keep.name != n.Name || !slices.Equal(keep.mac, mac) {
		if _, e = tx.ExecContext(c, "UPDATE network_interfaces SET network_id=?,name=?,mac_address=? WHERE id=?", n.NetworkID, n.Name, []byte(mac), keep.id); e != nil {
			return e
		}
	}
	for _, ip := range n.IPAddresses {
		if keep.network == n.NetworkID && slices.Contains(ips, ip) {
			continue
		}
		_, e = tx.ExecContext(c, "INSERT INTO ip_addresses(network_id,interface_id,ip_address) VALUES(?,?,INET_ATON(?))", n.NetworkID, keep.id, ip)
		if errors.Is(classify(e), d.ErrConflict) {
			return d.IPConflict{Address: ip}
		}
		if e != nil {
			return e
		}
	}
	return nil
}
