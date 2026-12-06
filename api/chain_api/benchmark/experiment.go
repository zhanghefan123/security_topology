package benchmark

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"zhanghefan123/security_topology/cmd/variables"
	"zhanghefan123/security_topology/modules/entities/types"
)

// Preserve the experiment-wide time axis (including idle/attack intervals).
// It reads cumulative task totals, never consumes/reset counters owned by a task.
var experiment struct {
	sync.Mutex
	current *experimentRecorder
}

type experimentSample struct {
	Timestamp time.Time
	Rate      float64
}
type experimentRecorder struct {
	mu        sync.Mutex
	chain     types.ChainType
	samples   []experimentSample
	stop      chan struct{}
	done      chan struct{}
	stopOnce  sync.Once
	directory string
}

func StartExperiment(chain types.ChainType) {
	experiment.Lock()
	defer experiment.Unlock()
	if experiment.current != nil {
		return
	}
	g := &experimentRecorder{chain: chain, stop: make(chan struct{}), done: make(chan struct{}), directory: fmt.Sprintf("./result/result%d", variables.UserSelectedExperimentNumber)}
	experiment.current = g
	last, count := time.Now(), confirmedTransactionCount()
	go func() {
		defer close(g.done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		sample := func() {
			now, total := time.Now(), confirmedTransactionCount()
			elapsed := now.Sub(last).Seconds()
			if elapsed <= 0 {
				return
			}
			g.mu.Lock()
			g.samples = append(g.samples, experimentSample{Timestamp: now, Rate: float64(total-count) / elapsed})
			g.mu.Unlock()
			last, count = now, total
		}
		for {
			select {
			case <-g.stop:
				sample()
				return
			case <-ticker.C:
				sample()
			}
		}
	}()
}

func StopExperiment() error {
	if err := StopAndWait(); err != nil {
		return err
	}
	experiment.Lock()
	defer experiment.Unlock()
	g := experiment.current
	if g == nil {
		return nil
	}
	g.stopOnce.Do(func() { close(g.stop) })
	<-g.done
	if err := g.writeResult(); err != nil {
		return err
	}
	experiment.current = nil
	return nil
}

func (g *experimentRecorder) writeResult() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := os.MkdirAll(g.directory, 0755); err != nil {
		return err
	}
	var out strings.Builder
	for _, point := range g.samples {
		fmt.Fprintf(&out, "time: %s, value: %v\n", point.Timestamp.Format("15:04:05.000"), point.Rate)
	}
	return os.WriteFile(filepath.Join(g.directory, g.chain.String()+"_result.txt"), []byte(out.String()), 0644)
}
