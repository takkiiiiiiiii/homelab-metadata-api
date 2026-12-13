package integration

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	driver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/config"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/controller"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/dto"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/infra/mysql"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/usecase"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	port := os.Getenv("METADATA_TEST_PORT")
	if port == "" {
		t.Skip("METADATA_TEST_PORT unset; requires isolated MySQL 8.4 metadata_test")
	}
	if n, e := strconv.Atoi(port); e != nil || n < 1 || n > 65535 {
		t.Fatal("invalid port")
	}
	db, e := mysql.Open(config.Config{DBAddress: net.JoinHostPort("127.0.0.1", port), DBUser: "metadata_test", DBName: "metadata_test", DBPassword: os.Getenv("METADATA_TEST_PASSWORD"), Open: 5, Idle: 2})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	var version, name string
	if e = db.QueryRow("SELECT VERSION(), DATABASE()").Scan(&version, &name); e != nil || !strings.HasPrefix(version, "8.4.") || name != "metadata_test" {
		t.Fatal("expected dedicated MySQL 8.4", version, name, e)
	}
	return db
}

func request(h http.Handler, method, path string, v any) *httptest.ResponseRecorder {
	var body []byte
	if v != nil {
		var e error
		body, e = json.Marshal(v)
		if e != nil {
			panic(e)
		}
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer test-management")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestLifecycle(t *testing.T) {
	db := testDB(t)
	repo := mysql.New(db)
	s := usecase.New(repo, repo, repo, repo, nil)
	h := controller.Router(s, "test-management", db.PingContext, slog.New(slog.NewTextHandler(io.Discard, nil)))
	check := func(method, path string, v any, status int) string {
		t.Helper()
		w := request(h, method, path, v)
		if w.Code != status {
			t.Fatalf("%s expected %d got %d %s", method, status, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	check("GET", "/readyz", nil, 200)
	pub, _, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	k, e := ssh.NewPublicKey(pub)
	if e != nil {
		t.Fatal(e)
	}
	var key dto.SSHKey
	raw := check("POST", "/api/v1/ssh-keys", dto.KeyInput{Name: "integration", PublicKey: string(ssh.MarshalAuthorizedKey(k))}, 201)
	if e = json.Unmarshal([]byte(raw), &key); e != nil {
		t.Fatal(e)
	}
	keyPath := fmt.Sprintf("/api/v1/ssh-keys/%d", key.ID)
	t.Cleanup(func() { request(h, "DELETE", keyPath, nil) })
	id := uuid.NewString()
	path := "/api/v1/instances/" + id
	t.Cleanup(func() { request(h, "DELETE", path, nil) })
	token := strings.ReplaceAll(uuid.NewString(), "-", "")
	v := dto.PutInstance{MetadataToken: token, InstanceFields: dto.InstanceFields{Hostname: "test-" + id[:8], HypervisorID: 1, Role: "dns", Environment: "test", NetworkInterfaces: []dto.NIC{{Name: "nic0", NetworkID: 1, MACAddress: "52:54:00:00:01:01", IPAddresses: []string{"192.168.100.11"}}}, SSHKeyIDs: []uint64{key.ID}, CloudConfig: dto.Cloud{Username: "tester", Timezone: "UTC", Packages: []string{"bind9"}, DisableRoot: true}}}
	raw = check("PUT", path, v, 201)
	if strings.Contains(raw, token) || strings.Contains(raw, "token_hash") {
		t.Fatal("management response exposed token")
	}
	var digest, mac string
	var iface uint64
	if e = db.QueryRow("SELECT HEX(i.metadata_token_hash),n.id,HEX(n.mac_address) FROM instances i JOIN network_interfaces n ON i.id=n.instance_id WHERE i.id=?", id).Scan(&digest, &iface, &mac); e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256([]byte(token))
	if !strings.EqualFold(digest, hex.EncodeToString(sum[:])) || mac != "525400000101" {
		t.Fatal("binary encoding")
	}
	snapshot := func() string {
		t.Helper()
		var stamp string
		e := db.QueryRow(`SELECT CONCAT_WS('|',i.updated_at,n.id,n.updated_at,a.id,a.updated_at,k.created_at,c.updated_at)
 FROM instances i JOIN network_interfaces n ON n.instance_id=i.id JOIN ip_addresses a ON a.interface_id=n.id JOIN instance_ssh_keys k ON k.instance_id=i.id JOIN cloud_configs c ON c.instance_id=i.id WHERE i.id=? AND a.ip_address=INET_ATON('192.168.100.11')`, id).Scan(&stamp)
		if e != nil {
			t.Fatal(e)
		}
		return stamp
	}
	before := snapshot()
	if raw != check("PUT", path, v, 200) || before != snapshot() {
		t.Fatal("repeat PUT changed state")
	}
	if raw != check("GET", path, nil, 200) {
		t.Fatal("GET differs from PUT")
	}
	seed := "/nocloud/" + id + "/" + token + "/"
	for f, want := range map[string]string{"meta-data": id, "user-data": strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))), "network-config": "192.168.100.11/24", "vendor-data": ""} {
		w := request(h, "GET", seed+f, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) || w.Header().Get("Cache-Control") != "no-store" || (f == "vendor-data" && w.Body.Len() != 0) {
			t.Fatal(f, w.Code)
		}
	}
	check("GET", "/nocloud/"+id+"/"+strings.Repeat("x", 32)+"/meta-data", nil, 404)
	check("DELETE", keyPath, nil, 409)
	// Fail after updating the parent, while inserting a reserved IP.
	v.Role = "changed"
	v.NetworkInterfaces[0].IPAddresses = []string{"192.168.100.15"}
	check("PUT", path, v, 409)
	if raw != check("GET", path, nil, 200) || before != snapshot() {
		t.Fatal("transaction did not roll back")
	}
	v.Role = "dns"
	v.NetworkInterfaces[0].IPAddresses = []string{"192.168.100.11", "192.168.100.12"}
	check("PUT", path, v, 200)
	if before != snapshot() {
		t.Fatal("unchanged child was rewritten")
	}
	r, e := db.Exec(`INSERT INTO networks(name,network_address,prefix_length,gateway,nameservers) VALUES(?,INET_ATON('10.1.0.0'),24,INET_ATON('10.1.0.1'),JSON_ARRAY())`, "test-"+id)
	if e != nil {
		t.Fatal(e)
	}
	nid, e := r.LastInsertId()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Exec("DELETE FROM networks WHERE id=?", nid) })
	_, e = db.Exec("INSERT INTO ip_addresses(network_id,interface_id,ip_address) VALUES(?,?,INET_ATON('10.1.0.10'))", nid, iface)
	me, ok := e.(*driver.MySQLError)
	if !ok || me.Number != 1452 {
		t.Fatal("composite foreign key", e)
	}
	other := uuid.NewString()
	otherPath := "/api/v1/instances/" + other
	t.Cleanup(func() { request(h, "DELETE", otherPath, nil) })
	v.MetadataToken = strings.ReplaceAll(other, "-", "")
	v.Hostname = "test-" + other[:8]
	v.NetworkInterfaces[0].IPAddresses = []string{"192.168.100.13"}
	check("PUT", otherPath, v, 409)
	check("GET", otherPath, nil, 404)
	v.NetworkInterfaces[0].MACAddress = "52:54:00:00:01:02"
	third := uuid.NewString()
	thirdPath := "/api/v1/instances/" + third
	t.Cleanup(func() { request(h, "DELETE", thirdPath, nil) })
	b := v
	b.Hostname = "test-" + third[:8]
	b.MetadataToken = strings.ReplaceAll(third, "-", "")
	b.NetworkInterfaces = []dto.NIC{{Name: "nic0", NetworkID: 1, MACAddress: "52:54:00:00:01:03", IPAddresses: []string{"192.168.100.13"}}}
	results := make(chan int, 2)
	go func() { results <- request(h, "PUT", otherPath, v).Code }()
	go func() { results <- request(h, "PUT", thirdPath, b).Code }()
	first, second := <-results, <-results
	if !(first == 201 && second == 409 || first == 409 && second == 201) {
		t.Fatal("concurrent PUT", first, second)
	}
	for _, p := range []string{path, otherPath, thirdPath, path} {
		check("DELETE", p, nil, 204)
	}
	for _, table := range []string{"network_interfaces", "cloud_configs", "instance_ssh_keys"} {
		var count int
		if e = db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE instance_id=?", id).Scan(&count); e != nil || count != 0 {
			t.Fatal(table, count, e)
		}
	}
	var assigned, reserved int
	if e = db.QueryRow("SELECT COUNT(interface_id),COUNT(*)-COUNT(interface_id) FROM ip_addresses WHERE network_id=1").Scan(&assigned, &reserved); e != nil || assigned != 0 || reserved != 4 {
		t.Fatal("IP cleanup", assigned, reserved, e)
	}
	check("GET", keyPath, nil, 200)
	check("DELETE", keyPath, nil, 204)
}

func TestUnavailable(t *testing.T) {
	db := testDB(t)
	db.Close()
	h := controller.Router(nil, "test", db.PingContext, slog.Default())
	for p, status := range map[string]int{"/healthz": 200, "/readyz": 503} {
		if got := request(h, "GET", p, nil).Code; got != status {
			t.Fatal(p, got)
		}
	}
}
