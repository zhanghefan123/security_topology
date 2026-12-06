package pvm

import (
	"errors"
	"testing"
)

// These tests use an in-memory host; they never execute insmod/rmmod.
type fakeModule struct {
	present                      bool
	loads, unloads               int
	loadErr, unloadErr, probeErr error
}

func (f *fakeModule) loaded() (bool, error) { return f.present, f.probeErr }
func (f *fakeModule) load(string) error {
	f.loads++
	if f.loadErr == nil {
		f.present = true
	}
	return f.loadErr
}
func (f *fakeModule) unload() error {
	f.unloads++
	if f.unloadErr == nil {
		f.present = false
	}
	return f.unloadErr
}

func TestBorrowedModuleSurvivesCleanup(t *testing.T) {
	host := &fakeModule{present: true}
	lease := &Lease{system: host}
	if err := lease.EnsureLoaded("unused"); err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
	if lease.Owned() || !host.present || host.loads != 0 || host.unloads != 0 {
		t.Fatal("cleanup must not unload an externally owned module")
	}
}

func TestOwnedModuleLoadsOnceAndReleasesOnce(t *testing.T) {
	host := &fakeModule{}
	lease := &Lease{system: host}
	for i := 0; i < 2; i++ {
		if err := lease.EnsureLoaded("pvm.ko"); err != nil {
			t.Fatal(err)
		}
	}
	if !lease.Owned() || host.loads != 1 {
		t.Fatal("repeated ensure must preserve ownership without reloading")
	}
	for i := 0; i < 2; i++ {
		if err := lease.Release(); err != nil {
			t.Fatal(err)
		}
	}
	if lease.Owned() || host.present || host.unloads != 1 {
		t.Fatal("successful cleanup must release exactly once")
	}
}

func TestFailedLoadDoesNotTakeOwnership(t *testing.T) {
	host := &fakeModule{loadErr: errors.New("invalid module format")}
	lease := &Lease{system: host}
	if err := lease.EnsureLoaded("pvm.ko"); err == nil {
		t.Fatal("load failure must stop startup")
	}
	if err := lease.Release(); err != nil || lease.Owned() || host.unloads != 0 {
		t.Fatal("failed load must not unload someone else's module")
	}
}

func TestFailedUnloadKeepsOwnershipForRetry(t *testing.T) {
	host := &fakeModule{}
	lease := &Lease{system: host}
	if err := lease.EnsureLoaded("pvm.ko"); err != nil {
		t.Fatal(err)
	}
	host.unloadErr = errors.New("module in use")
	if err := lease.Release(); err == nil || !lease.Owned() || !host.present {
		t.Fatal("failed cleanup must keep module and ownership")
	}
	host.unloadErr = nil
	if err := lease.Release(); err != nil || lease.Owned() || host.present {
		t.Fatal("retry should release successfully")
	}
}

func TestMissingModuleAndProbeFailureOnRelease(t *testing.T) {
	host := &fakeModule{}
	lease := &Lease{system: host}
	if err := lease.EnsureLoaded("pvm.ko"); err != nil {
		t.Fatal(err)
	}
	host.probeErr = errors.New("permission denied")
	if err := lease.Release(); err == nil || !lease.Owned() || host.unloads != 0 {
		t.Fatal("unknown host state must not be treated as an absent module")
	}
	host.probeErr, host.present = nil, false
	if err := lease.Release(); err != nil || lease.Owned() || host.unloads != 0 {
		t.Fatal("already absent module should clear ownership without rmmod")
	}
}
