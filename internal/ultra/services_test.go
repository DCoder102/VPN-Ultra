package ultra

import (
	"context"
	"testing"
)

func TestServiceBoundary(t *testing.T) {
	var calls [][]string
	run := func(_ context.Context, a ...string) ([]byte, error) {
		calls = append(calls, a)
		return []byte("LoadState=loaded\nActiveState=inactive\nUnitFileState=disabled\n"), nil
	}
	for _, item := range [][2]string{{"ssh", "stop"}, {"mieru", "--help"}, {"../nebula", "start"}, {"headscale", "reboot"}} {
		if changeService(t.Context(), item[0], item[1], run) == nil || len(calls) != 0 {
			t.Fatal("untrusted arguments reached systemctl")
		}
	}
	for _, row := range serviceCatalog() {
		calls = nil
		if err := changeService(t.Context(), row.ID, "start", run); err != nil || len(calls) != 2 || len(calls[1]) != 2 || calls[1][1] != row.Unit {
			t.Fatal(row.ID, err)
		}
	}
}

func TestCoreStateUnavailable(t *testing.T) {
	for _, load := range []string{"not-found", "masked", "error"} {
		calls := 0
		run := func(_ context.Context, a ...string) ([]byte, error) {
			calls++
			return []byte("LoadState=" + load + "\nActiveState=inactive\n"), nil
		}
		if changeService(t.Context(), "nebula", "start", run) == nil || calls != 1 {
			t.Fatal(load)
		}
	}
}

func TestProvisionRejectsUnknown(t *testing.T) {
	for _, item := range [][2]string{{"ssh", "install"}, {"../headscale", "remove"}, {"mieru", "arbitrary"}} {
		if provisionCore(t.Context(), item[0], item[1]) == nil {
			t.Fatal("unrecognized package request accepted")
		}
	}
}
