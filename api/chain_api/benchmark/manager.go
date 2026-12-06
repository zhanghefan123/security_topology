package benchmark

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"zhanghefan123/security_topology/api/chain_api/benchmark/driver"
	"zhanghefan123/security_topology/api/chain_api/chainmaker_api"
	"zhanghefan123/security_topology/api/chain_api/fabric_api"
	"zhanghefan123/security_topology/api/chain_api/fisco_bcos_api"
	"zhanghefan123/security_topology/cmd/variables"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/types"
)

// One topology owns at most one task, including SDK cleanup and result export.
var benchmarks struct {
	sync.Mutex
	task                *Task
	done                chan struct{}
	confirmedBeforeTask uint64
}

func Start(chainType types.ChainType, options Options, fiscoNodeID int) (*Snapshot, error) {
	if err := options.Validate(); err != nil {
		return nil, err
	}
	benchmarks.Lock()
	defer benchmarks.Unlock()
	if benchmarks.done != nil {
		select {
		case <-benchmarks.done:
		default:
			return nil, fmt.Errorf("a benchmark is already preparing, running or cleaning up")
		}
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(random[:])
	var adapter driver.Driver
	switch chainType {
	case types.ChainType_ChainMaker:
		adapter = chainmaker_api.NewDriver(id, options.TimeoutSeconds, options.Contract)
	case types.ChainType_HyperledgerFabric:
		adapter = fabric_api.NewDriver(time.Duration(options.TimeoutSeconds)*time.Second, options.Contract)
	case types.ChainType_FiscoBcos:
		if fiscoNodeID < 1 {
			return nil, fmt.Errorf("no running FISCO node")
		}
		cfg := configs.TopConfiguration
		port := cfg.StartTopologyParams.BlockChainParams.FiscoBcosParams.RpcStartPort + fiscoNodeID - 1
		adapter = fisco_bcos_api.NewDriver(cfg.PathConfig.FiscoBcosExamplePath, port, fiscoNodeID, options.Contract)
	default:
		return nil, fmt.Errorf("unsupported blockchain")
	}
	if benchmarks.task != nil {
		benchmarks.confirmedBeforeTask += benchmarks.task.SuccessCount()
	}
	task := NewTask(id, chainType.String(), options, adapter)
	benchmarks.task = task
	done := make(chan struct{})
	benchmarks.done = done
	directory := fmt.Sprintf("./result/result%d", variables.UserSelectedExperimentNumber)
	go func() {
		defer close(done)
		task.Run()
		task.SetExportError(writeBenchmark(directory, task.Snapshot()))
	}()
	snapshot := task.Snapshot()
	return &snapshot, nil
}

func Current() *Snapshot {
	benchmarks.Lock()
	defer benchmarks.Unlock()
	if benchmarks.task == nil {
		return nil
	}
	s := benchmarks.task.Snapshot()
	return &s
}

func Stop(expectedID string) (*Snapshot, error) {
	benchmarks.Lock()
	defer benchmarks.Unlock()
	if benchmarks.task == nil {
		return nil, nil
	}
	s := benchmarks.task.Snapshot()
	if expectedID != "" && s.ID != expectedID {
		return nil, fmt.Errorf("benchmark task changed; refresh before stopping")
	}
	benchmarks.task.Stop()
	s = benchmarks.task.Snapshot()
	return &s, nil
}

// Stop before deleting topology resources or replacing its configuration.
func StopAndWait() error {
	benchmarks.Lock()
	task, done := benchmarks.task, benchmarks.done
	benchmarks.Unlock()
	if task == nil {
		return nil
	}
	task.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(task.Snapshot().Options.DrainSeconds+5)*time.Second)
	defer cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("benchmark SDK cleanup still pending; retry after it finishes")
	}
}

func confirmedTransactionCount() uint64 {
	benchmarks.Lock()
	defer benchmarks.Unlock()
	total := benchmarks.confirmedBeforeTask
	if benchmarks.task != nil {
		total += benchmarks.task.SuccessCount()
	}
	return total
}

func writeBenchmark(directory string, snapshot Snapshot) error {
	if err := os.MkdirAll(directory, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, "tps-"+snapshot.ID+".json"), data, 0644)
}
