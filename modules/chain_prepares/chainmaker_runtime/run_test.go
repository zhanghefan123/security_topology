package chainmaker_runtime

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func preparedRun(t *testing.T, root string) *Run {
	t.Helper()
	r, err := New(root, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.InitializeDirectories(); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(r.CryptoDir(), 0700); err != nil {
		t.Fatal(err)
	}
	node, err := r.Node(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{r.SDKConfig(), filepath.Join(node.Config, "chainmaker.yml"), filepath.Join(r.CryptoDir(), "identity.crt")} {
		if err = os.WriteFile(path, []byte("fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// Recreating a topology must never pair new identities with a previous ledger.
func TestNewRunDoesNotReuseLedger(t *testing.T) {
	root := t.TempDir()
	old := preparedRun(t, root)
	if err := old.Ready([]string{"old-peer"}); err != nil {
		t.Fatal(err)
	}
	oldNode, _ := old.Node(1)
	ledger := filepath.Join(oldNode.Data, "ledger")
	if err := os.WriteFile(ledger, []byte("old database"), 0600); err != nil {
		t.Fatal(err)
	}
	next := preparedRun(t, root)
	if old.ID == next.ID || old.Root == next.Root {
		t.Fatal("new run reused old directory")
	}
	if err := next.Ready([]string{"new-peer"}); err != nil {
		t.Fatal(err)
	}
	nextNode, _ := next.Node(1)
	if entries, err := os.ReadDir(nextNode.Data); err != nil || len(entries) != 0 {
		t.Fatalf("new data directory is not empty: %v", err)
	}
	if contents, err := os.ReadFile(ledger); err != nil || string(contents) != "old database" {
		t.Fatal("previous run was modified")
	}
	// Runtime database writes are allowed and must not invalidate configuration.
	if err := old.RequireReady(); err != nil {
		t.Fatal(err)
	}
}

func TestReadinessRejectsPartialFailedAndChangedRuns(t *testing.T) {
	var absent *Run
	if absent.RequireReady() == nil {
		t.Fatal("accepted missing run")
	}
	r := preparedRun(t, t.TempDir())
	if r.RequireReady() == nil {
		t.Fatal("accepted incomplete generation")
	}
	if err := r.Ready([]string{"peer"}); err != nil {
		t.Fatal(err)
	}
	if err := r.RequireReady(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.SDKConfig(), []byte("different identity"), 0600); err != nil {
		t.Fatal(err)
	}
	if r.RequireReady() == nil {
		t.Fatal("accepted changed SDK identity configuration")
	}
	if err := r.Fail(errors.New("interrupted generation")); err != nil {
		t.Fatal(err)
	}
	if r.RequireReady() == nil {
		t.Fatal("accepted failed run")
	}
}

func TestReadyRejectsPreexistingData(t *testing.T) {
	r := preparedRun(t, t.TempDir())
	n, _ := r.Node(1)
	if err := os.WriteFile(filepath.Join(n.Data, "ledger"), []byte("stale"), 0600); err != nil {
		t.Fatal(err)
	}
	if r.Ready([]string{"new-peer"}) == nil {
		t.Fatal("sealed new identities with old data")
	}
	if r.RequireReady() == nil {
		t.Fatal("rejected generation became ready")
	}
}
