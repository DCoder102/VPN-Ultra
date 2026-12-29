package ultra

import (
	"context"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"os"
	"strconv"
	"testing"
)

func TestSoftIsolated(t *testing.T) {
	if os.Getenv("VU_ISOLATED_SOFT_TEST") != "1" {
		t.Skip("requires a disposable isolated SoftEther hub")
	}
	here, e := os.Readlink("/proc/self/ns/net")
	host, err := os.Readlink("/proc/1/ns/net")
	if e != nil || err != nil || here == host {
		t.Fatal("requires a separate network namespace")
	}
	port, err := strconv.Atoi(os.Getenv("VU_TEST_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := newSoftAPI(softRoot, port)
	if err != nil {
		t.Fatal(err)
	}
	defer a.client.CloseIdleConnections()
	ctx := context.Background()
	user := model.VPNAccess{Login: "vu" + randomHex(7), Password: randomHex(16), Inbounds: []int{softID}}
	for _, enabled := range []bool{true, true, false} {
		var users []model.VPNAccess
		if enabled {
			users = []model.VPNAccess{user}
		}
		if err = a.reconcile(ctx, users); err != nil {
			t.Fatal(err)
		}
		var n nativeSample
		if err = a.snapshot(ctx, &n); err != nil {
			t.Fatal(err)
		}
		if _, ok := n.soft[user.Login]; ok != enabled {
			t.Fatal("unexpected provisioning or counters", enabled)
		}
	}
}
