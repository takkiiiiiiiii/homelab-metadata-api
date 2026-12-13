package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/controller"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/dto"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/infra/mysql"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/usecase"
)

func networkFixture(t *testing.T, db *sql.DB) (http.Handler, string, dto.PutInstance) {
	t.Helper()
	repo := mysql.New(db)
	service := usecase.New(repo, repo, repo, repo, nil)
	h := controller.Router(service, "test-management", db.PingContext, slog.New(slog.NewTextHandler(io.Discard, nil)))
	id := uuid.NewString()
	t.Cleanup(func() {
		if _, err := db.Exec("DELETE FROM instances WHERE id=?", id); err != nil {
			t.Error(err)
		}
	})
	return h, id, dto.PutInstance{
		MetadataToken: strings.ReplaceAll(uuid.NewString(), "-", ""),
		InstanceFields: dto.InstanceFields{
			Hostname: "test-" + id[:8], HypervisorID: 1, Role: "dns", Environment: "test",
			NetworkInterfaces: []dto.NIC{{Name: "nic0", NetworkID: 1, MACAddress: "52:54:00:00:02:01", IPAddresses: []string{"192.168.100.42"}}},
			SSHKeyIDs:         []uint64{}, CloudConfig: dto.Cloud{Username: "tester", Timezone: "UTC", Packages: []string{}},
		},
	}
}

// Only sessions for the test user are visible. Observe the locking read at MySQL
// so the test cannot pass just because the PUT goroutine was scheduled late.
func waitForNetworkLock(t *testing.T, db *sql.DB, result <-chan int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM information_schema.PROCESSLIST
			WHERE ID <> CONNECTION_ID() AND DB = DATABASE()
			AND UPPER(INFO) LIKE '%FROM NETWORKS%FOR UPDATE%'
		)`).Scan(&waiting)
		if err != nil {
			t.Fatal("observing the pending PUT", err)
		}
		if waiting {
			return
		}
		select {
		case status := <-result:
			t.Fatalf("PUT completed while network row was locked: HTTP %d", status)
		case <-ctx.Done():
			t.Fatal("PUT did not reach the network locking read")
		case <-ticker.C:
		}
	}
}

func TestPutValidatesNetworkAfterLockWait(t *testing.T) {
	db := testDB(t)
	// This network belongs to this test. The home-lan seed is shared by other fixtures.
	result, err := db.Exec(`INSERT INTO networks(name,network_address,prefix_length,gateway,nameservers)
		VALUES(?,INET_ATON('10.21.0.0'),24,INET_ATON('10.21.0.1'),JSON_ARRAY())`, "test-"+uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	networkID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DELETE FROM networks WHERE id=?", networkID); err != nil {
			t.Error(err)
		}
	})
	h, id, v := networkFixture(t, db)
	path := "/api/v1/instances/" + id
	v.NetworkInterfaces[0].NetworkID = uint64(networkID)
	v.NetworkInterfaces[0].IPAddresses = []string{"10.21.0.42"}

	editor, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer editor.Rollback()
	if _, err = editor.Exec(`UPDATE networks SET dhcp_start=INET_ATON('10.21.0.40'),dhcp_end=INET_ATON('10.21.0.49') WHERE id=?`, networkID); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() { done <- request(h, "PUT", path, v).Code }()
	waitForNetworkLock(t, db, done)
	if err = editor.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 422 {
			t.Fatalf("fixed IP now in DHCP range: got HTTP %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PUT still waiting after editor committed")
	}
	if w := request(h, "GET", path, nil); w.Code != 404 {
		t.Fatalf("failed create left an instance: %d", w.Code)
	}
	v.NetworkInterfaces[0].IPAddresses = []string{"10.21.0.50"}
	created := request(h, "PUT", path, v)
	if created.Code != 201 {
		t.Fatal("valid retry", created.Code, created.Body.String())
	}
	v.Role = "changed"
	v.NetworkInterfaces[0].IPAddresses = []string{"10.21.0.49"}
	if w := request(h, "PUT", path, v); w.Code != 422 {
		t.Fatal("invalid update", w.Code)
	}
	if w := request(h, "GET", path, nil); w.Code != 200 || w.Body.String() != created.Body.String() {
		t.Fatal("invalid update changed the persisted aggregate")
	}
}

func TestStoredNICCardinality(t *testing.T) {
	db := testDB(t)
	h, id, v := networkFixture(t, db)
	path := "/api/v1/instances/" + id
	seed := "/nocloud/" + id + "/" + v.MetadataToken + "/"
	if w := request(h, "PUT", path, v); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(h, "GET", seed+"network-config", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "192.168.100.42/24") {
		t.Fatal("single NIC", w.Code, w.Body.String())
	}

	second := dto.NIC{Name: "nic1", NetworkID: 1, MACAddress: "52:54:00:00:02:02", IPAddresses: []string{"192.168.100.43"}}
	v.NetworkInterfaces = append(v.NetworkInterfaces, second)
	if w := request(h, "PUT", path, v); w.Code != 400 {
		t.Fatal("multiple NIC PUT", w.Code)
	}
	// Simulate pre-existing data that the single-NIC PUT API cannot create.
	if _, err := db.Exec("INSERT INTO network_interfaces(instance_id,network_id,name,mac_address) VALUES(?,?,?,UNHEX(REPLACE(?,':','')))", id, second.NetworkID, second.Name, second.MACAddress); err != nil {
		t.Fatal(err)
	}
	w := request(h, "GET", path, nil)
	var instance dto.Instance
	if err := json.Unmarshal(w.Body.Bytes(), &instance); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(instance.NetworkInterfaces) != 2 || instance.NetworkInterfaces[0].Name != "nic0" || instance.NetworkInterfaces[1].MACAddress != second.MACAddress {
		t.Fatal("stored NICs missing from GET", w.Code, instance.NetworkInterfaces)
	}
	w = request(h, "GET", "/api/v1/instances", nil)
	var instances []dto.Instance
	if err := json.Unmarshal(w.Body.Bytes(), &instances); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range instances {
		if row.ID == id && len(row.NetworkInterfaces) == 2 {
			found = true
		}
	}
	if w.Code != 200 || !found {
		t.Fatal("stored NICs missing from list", w.Code)
	}

	checkInvalid := func() {
		t.Helper()
		w := request(h, "GET", seed+"network-config", nil)
		if w.Code != 422 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "exactly one NIC") || strings.Contains(w.Body.String(), "routes:") {
			t.Fatal("invalid network-config", w.Code, w.Body.String())
		}
	}
	checkInvalid()
	if w := request(h, "GET", "/nocloud/"+id+"/"+strings.Repeat("x", 32)+"/network-config", nil); w.Code != 404 {
		t.Fatal("unauthorized", w.Code)
	}
	if w := request(h, "GET", seed+"meta-data", nil); w.Code != 200 {
		t.Fatal("meta-data", w.Code)
	}
	if _, err := db.Exec("DELETE FROM network_interfaces WHERE instance_id=?", id); err != nil {
		t.Fatal(err)
	}
	checkInvalid()
}
