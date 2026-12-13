package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	m "github.com/go-sql-driver/mysql"

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/config"
	d "github.com/takkiiiiiiiii/homelab-metadata-api/internal/domain"
)

type Store struct{ db *sql.DB }

func New(db *sql.DB) *Store { return &Store{db} }
func Open(c config.Config) (*sql.DB, error) {
	cfg := m.NewConfig()
	cfg.User = c.DBUser
	cfg.Passwd = c.DBPassword
	cfg.Net = "tcp"
	cfg.Addr = c.DBAddress
	cfg.DBName = c.DBName
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Timeout = 3 * time.Second
	cfg.ReadTimeout = 8 * time.Second
	cfg.WriteTimeout = 8 * time.Second
	cfg.Params = map[string]string{"time_zone": "'+00:00'"}
	connector, e := m.NewConnector(cfg)
	if e != nil {
		return nil, e
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(c.Open)
	db.SetMaxIdleConns(c.Idle)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

func classify(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return d.ErrMissing
	}
	var me *m.MySQLError
	if errors.As(e, &me) {
		switch me.Number {
		case 1062, 1451:
			return d.ErrConflict
		case 1452:
			return d.ErrMissing
		case 3819:
			return d.ErrNetwork
		case 1040, 1205, 1213:
			return d.ErrUnavailable
		}
	}
	var ne net.Error
	if errors.As(e, &ne) || errors.Is(e, driver.ErrBadConn) || errors.Is(e, m.ErrInvalidConn) {
		return d.ErrUnavailable
	}
	return e
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type scanner interface{ Scan(...any) error }

func list[T any](ctx context.Context, q queryer, stmt string, scan func(scanner) (T, error), args ...any) ([]T, error) {
	rows, e := q.QueryContext(ctx, stmt, args...)
	if e != nil {
		return nil, classify(e)
	}
	defer rows.Close()
	items := []T{}
	for rows.Next() {
		item, e := scan(rows)
		if e != nil {
			return nil, classify(e)
		}
		items = append(items, item)
	}
	return items, classify(rows.Err())
}

const hyper = "SELECT id,name,INET_NTOA(management_ip),description FROM hypervisors"

func scanHyper(s scanner) (h d.Hypervisor, e error) {
	e = s.Scan(&h.ID, &h.Name, &h.ManagementIP, &h.Description)
	return
}

func (s *Store) Hypervisors(c context.Context) ([]d.Hypervisor, error) {
	return list(c, s.db, hyper+" ORDER BY id", scanHyper)
}

func (s *Store) Hypervisor(c context.Context, id uint64) (d.Hypervisor, error) {
	v, e := scanHyper(s.db.QueryRowContext(c, hyper+" WHERE id=?", id))
	return v, classify(e)
}

const network = "SELECT id,name,CONCAT(INET_NTOA(network_address),'/',prefix_length),INET_NTOA(gateway),nameservers,INET_NTOA(dhcp_start),INET_NTOA(dhcp_end),description FROM networks"

func scanNetwork(s scanner) (n d.Network, e error) {
	var raw []byte
	e = s.Scan(&n.ID, &n.Name, &n.CIDR, &n.Gateway, &raw, &n.DHCPStart, &n.DHCPEnd, &n.Description)
	if e == nil {
		e = json.Unmarshal(raw, &n.Nameservers)
	}
	return
}

func (s *Store) Networks(c context.Context) ([]d.Network, error) {
	return list(c, s.db, network+" ORDER BY id", scanNetwork)
}

func (s *Store) Network(c context.Context, id uint64) (d.Network, error) {
	v, e := scanNetwork(s.db.QueryRowContext(c, network+" WHERE id=?", id))
	return v, classify(e)
}

func (s *Store) IPs(c context.Context, id uint64) ([]d.IP, error) {
	return list(c, s.db, "SELECT id,network_id,interface_id,INET_NTOA(ip_address),description FROM ip_addresses WHERE network_id=? ORDER BY ip_address", func(s scanner) (v d.IP, e error) {
		e = s.Scan(&v.ID, &v.NetworkID, &v.InterfaceID, &v.IPAddress, &v.Description)
		return
	}, id)
}

const keys = "SELECT id,name,public_key FROM ssh_keys"

func scanKey(s scanner) (k d.SSHKey, e error) { e = s.Scan(&k.ID, &k.Name, &k.PublicKey); return }
func (s *Store) Keys(c context.Context) ([]d.SSHKey, error) {
	return list(c, s.db, keys+" ORDER BY id", scanKey)
}

func (s *Store) Key(c context.Context, id uint64) (d.SSHKey, error) {
	k, e := scanKey(s.db.QueryRowContext(c, keys+" WHERE id=?", id))
	return k, classify(e)
}

func (s *Store) CreateKey(c context.Context, name, typ, pub string, fp [32]byte) (d.SSHKey, error) {
	r, e := s.db.ExecContext(c, "INSERT INTO ssh_keys(name,key_type,public_key,fingerprint) VALUES(?,?,?,?)", name, typ, pub, fp[:])
	if e != nil {
		return d.SSHKey{}, classify(e)
	}
	id, e := r.LastInsertId()
	return d.SSHKey{ID: uint64(id), Name: name, PublicKey: pub}, e
}

func (s *Store) DeleteKey(c context.Context, id uint64) error {
	r, e := s.db.ExecContext(c, "DELETE FROM ssh_keys WHERE id=?", id)
	if e != nil {
		return classify(e)
	}
	n, e := r.RowsAffected()
	if n == 0 && e == nil {
		return d.ErrMissing
	}
	return e
}

func (s *Store) DeleteInstance(c context.Context, id string) error {
	_, e := s.db.ExecContext(c, "DELETE FROM instances WHERE id=?", id)
	return classify(e)
}

func readCloud(raw []byte, c *d.Cloud) error {
	c.Packages = []string{}
	if raw != nil {
		return json.Unmarshal(raw, &c.Packages)
	}
	return nil
}

func load(c context.Context, tx *sql.Tx, id string) (d.Instance, error) {
	v := d.Instance{ID: id}
	var hash, raw []byte
	cc := &v.CloudConfig
	e := tx.QueryRowContext(c, `SELECT i.hostname,i.hypervisor_id,i.role,i.environment,i.description,i.metadata_token_hash,
 c.username,c.timezone,c.ssh_pwauth,c.disable_root,c.sudo_nopasswd,c.package_update,c.packages,c.vendor_data
 FROM instances i JOIN cloud_configs c ON c.instance_id=i.id WHERE i.id=?`, id).Scan(&v.Hostname, &v.HypervisorID, &v.Role, &v.Environment, &v.Description, &hash, &cc.Username, &cc.Timezone, &cc.SSHPwauth, &cc.DisableRoot, &cc.SudoNopasswd, &cc.PackageUpdate, &raw, &cc.VendorData)
	if e != nil {
		return v, classify(e)
	}
	if len(hash) != 32 {
		return v, fmt.Errorf("invalid stored digest length")
	}
	copy(v.TokenHash[:], hash)
	if e = readCloud(raw, cc); e != nil {
		return v, e
	}
	rows, e := tx.QueryContext(c, `SELECT n.id,n.name,n.network_id,n.mac_address,INET_NTOA(a.ip_address)
 FROM network_interfaces n LEFT JOIN ip_addresses a ON a.interface_id=n.id WHERE n.instance_id=? ORDER BY n.id,a.ip_address`, id)
	if e != nil {
		return v, classify(e)
	}
	defer rows.Close()
	var last uint64
	v.NetworkInterfaces = []d.NIC{}
	for rows.Next() {
		var nid uint64
		var n d.NIC
		var mac []byte
		var ip *string
		if e = rows.Scan(&nid, &n.Name, &n.NetworkID, &mac, &ip); e != nil {
			return v, e
		}
		if last != nid {
			n.MACAddress = net.HardwareAddr(mac).String()
			n.IPAddresses = []string{}
			v.NetworkInterfaces = append(v.NetworkInterfaces, n)
			last = nid
		}
		if ip != nil {
			n := &v.NetworkInterfaces[len(v.NetworkInterfaces)-1]
			n.IPAddresses = append(n.IPAddresses, *ip)
		}
	}
	if e = rows.Err(); e != nil {
		return v, classify(e)
	}
	v.SSHKeyIDs, e = list(c, tx, "SELECT ssh_key_id FROM instance_ssh_keys WHERE instance_id=? ORDER BY ssh_key_id", func(s scanner) (id uint64, e error) { e = s.Scan(&id); return }, id)
	return v, e
}

func (s *Store) Instance(c context.Context, id string) (d.Instance, error) {
	tx, e := s.db.BeginTx(c, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return d.Instance{}, classify(e)
	}
	defer tx.Rollback()
	v, e := load(c, tx, id)
	if e != nil {
		return v, e
	}
	return v, classify(tx.Commit())
}

func (s *Store) Instances(c context.Context) ([]d.Instance, error) {
	tx, e := s.db.BeginTx(c, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, classify(e)
	}
	defer tx.Rollback()
	ids, e := list(c, tx, "SELECT id FROM instances ORDER BY id", func(s scanner) (id string, e error) { e = s.Scan(&id); return })
	if e != nil {
		return nil, e
	}
	items := make([]d.Instance, 0, len(ids))
	for _, id := range ids {
		v, e := load(c, tx, id)
		if e != nil {
			return nil, e
		}
		items = append(items, v)
	}
	return items, classify(tx.Commit())
}
