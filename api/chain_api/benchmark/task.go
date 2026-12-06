package benchmark

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"
	"zhanghefan123/security_topology/api/chain_api/benchmark/driver"
)

type Options struct {
	Contract        string  `json:"contract,omitempty"` // Existing address/name; empty uses each chain's default preparation.
	Concurrency     int     `json:"concurrency"`
	DurationSeconds int     `json:"duration_seconds"` // Zero means stop manually.
	TargetTPS       float64 `json:"target_tps"`       // Global dispatch ceiling; zero disables extra pacing.
	TimeoutSeconds  int     `json:"timeout_seconds"`
	DrainSeconds    int     `json:"drain_seconds"`
	PrepareSeconds  int     `json:"prepare_seconds"`
}

func DefaultOptions() Options {
	return Options{Concurrency: 20, DurationSeconds: 60, TimeoutSeconds: 30, DrainSeconds: 30, PrepareSeconds: 120}
}

func (o Options) Validate() error {
	if len(o.Contract) > 256 {
		return fmt.Errorf("contract identifier is too long")
	}
	if o.Concurrency < 1 || o.Concurrency > 512 {
		return fmt.Errorf("concurrency must be between 1 and 512")
	}
	if o.DurationSeconds < 0 || o.DurationSeconds > 3600 {
		return fmt.Errorf("duration_seconds must be between 0 and 3600")
	}
	if math.IsNaN(o.TargetTPS) || math.IsInf(o.TargetTPS, 0) || o.TargetTPS < 0 || (o.TargetTPS > 0 && o.TargetTPS < 0.001) || o.TargetTPS > 1000000 {
		return fmt.Errorf("target_tps must be 0 or between 0.001 and 1000000")
	}
	if o.TimeoutSeconds < 1 || o.TimeoutSeconds > 600 || o.DrainSeconds < 1 || o.DrainSeconds > 600 || o.PrepareSeconds < 1 || o.PrepareSeconds > 600 {
		return fmt.Errorf("timeout, drain and preparation seconds must be between 1 and 600")
	}
	return nil
}

type Sample struct {
	Seconds    float64 `json:"seconds"`
	SentRate   float64 `json:"sent_rate"`
	SuccessTPS float64 `json:"success_tps"`
	Failed     uint64  `json:"failed"`
	Unknown    uint64  `json:"unknown"`
	InFlight   int     `json:"in_flight"`
}

type Snapshot struct {
	Contract       string    `json:"contract,omitempty"`
	ID             string    `json:"id"`
	Chain          string    `json:"chain"`
	Workload       string    `json:"workload"`
	State          string    `json:"state"`
	Options        Options   `json:"options"`
	CreatedAt      time.Time `json:"created_at"`
	StartedAt      time.Time `json:"started_at"`
	FinishedAt     time.Time `json:"finished_at"`
	PrepareSeconds float64   `json:"prepare_seconds"`
	Sent           uint64    `json:"sent"`
	Succeeded      uint64    `json:"succeeded"`
	Failed         uint64    `json:"failed"`
	Unknown        uint64    `json:"unknown"`
	Duplicates     uint64    `json:"duplicates"`
	InFlight       int       `json:"in_flight"`
	SDKActive      int       `json:"sdk_active"`
	MeanLatencyMS  float64   `json:"mean_latency_ms"`
	P95LatencyMS   float64   `json:"p95_latency_ms"` // Histogram upper bound for successful confirmations.
	Error          string    `json:"error,omitempty"`
	ExportError    string    `json:"export_error,omitempty"`
	Samples        []Sample  `json:"samples"`
}

type Task struct {
	mu                                  sync.Mutex
	snapshot                            Snapshot
	driver                              driver.Driver
	stop                                context.Context
	stopCancel                          context.CancelFunc
	pending                             map[string]time.Time
	confirmed                           map[string]struct{}
	latencySum                          float64
	latencies                           [32]uint64
	nextSend                            time.Time
	lastSample                          time.Time
	lastSent, lastSuccess               uint64
	windowStartSent, windowStartSuccess uint64 // 最近一个采样窗口起点的累计笔数，供结束时合并尾段。
}

func NewTask(id, chain string, options Options, adapter driver.Driver) *Task {
	ctx, cancel := context.WithCancel(context.Background())
	return &Task{
		snapshot: Snapshot{
			ID: id, Chain: chain, Workload: adapter.Description(), State: "preparing",
			Options: options, CreatedAt: time.Now(), Samples: []Sample{},
		},
		driver: adapter, stop: ctx, stopCancel: cancel,
		pending: make(map[string]time.Time), confirmed: make(map[string]struct{}),
	}
}

func (t *Task) Stop() {
	t.stopCancel()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.snapshot.State == "preparing" || t.snapshot.State == "running" {
		t.snapshot.State = "stopping"
	}
}
func (t *Task) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.snapshot
	s.Samples = append([]Sample{}, s.Samples...)
	return s
}
func (t *Task) SetExportError(err error) {
	if err != nil {
		t.mu.Lock()
		t.snapshot.ExportError = err.Error()
		t.mu.Unlock()
	}
}
func (t *Task) state(state, message string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.State = state
	if message != "" {
		t.snapshot.Error = message
	}
}

// An SDK ignoring cancellation keeps this task in "stopping". New tasks must
// remain blocked until it returns, rather than accumulating abandoned calls.
func (t *Task) Run() {
	defer t.stopCancel()
	prepareCtx, cancelPrepare := context.WithTimeout(t.stop, time.Duration(t.snapshot.Options.PrepareSeconds)*time.Second)
	prepared := make(chan error, 1)
	go func() {
		var err error
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("SDK preparation panic: %v", p)
			}
			prepared <- err
		}()
		err = t.driver.Prepare(prepareCtx)
	}()
	var prepareErr error
	select {
	case prepareErr = <-prepared:
	case <-prepareCtx.Done():
		t.state("stopping", "Preparation cancelled or timed out; waiting for SDK cleanup")
		prepareErr = <-prepared
	}
	if prepareErr == nil {
		prepareErr = prepareCtx.Err()
	}
	cancelPrepare()
	t.mu.Lock()
	t.snapshot.PrepareSeconds = time.Since(t.snapshot.CreatedAt).Seconds()
	t.mu.Unlock()
	if prepareErr != nil {
		if t.stop.Err() != nil {
			t.finish("completed", "Preparation stopped")
			return
		}
		t.finish("failed", prepareErr.Error())
		return
	}
	t.mu.Lock()
	if t.stop.Err() != nil {
		t.mu.Unlock()
		t.finish("completed", "")
		return
	}
	t.snapshot.Contract = t.driver.ContractID()
	t.snapshot.State = "running"
	t.snapshot.StartedAt = time.Now()
	t.lastSample = t.snapshot.StartedAt
	t.mu.Unlock()

	// Stopping dispatch does not cancel transactions already sent until drain expires.
	callCtx, cancelCalls := context.WithCancel(context.Background())
	defer cancelCalls()
	var workers sync.WaitGroup
	for i := 0; i < t.snapshot.Options.Concurrency; i++ {
		workers.Add(1)
		go func(worker int) { defer workers.Done(); t.worker(callCtx, worker) }(i)
	}
	workersDone := make(chan struct{})
	go func() { workers.Wait(); close(workersDone) }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var duration <-chan time.Time
	if t.snapshot.Options.DurationSeconds > 0 {
		timer := time.NewTimer(time.Duration(t.snapshot.Options.DurationSeconds) * time.Second)
		defer timer.Stop()
		duration = timer.C
	}
	for {
		select {
		case <-ticker.C:
			t.sample(false)
		case <-duration:
			t.Stop()
		case <-t.stop.Done():
			t.state("stopping", "")
			drain := time.NewTimer(time.Duration(t.snapshot.Options.DrainSeconds) * time.Second)
			for {
				select {
				case <-ticker.C:
					t.sample(false)
				case <-workersDone:
					drain.Stop()
					t.finish("completed", "")
					return
				case <-drain.C:
					cancelCalls()
					t.expirePending("Drain deadline reached; result unknown, waiting for SDK calls to return")
				}
			}
		}
	}
}

func (t *Task) finish(state, message string) {
	if err := closeDriver(t.driver); err != nil {
		state = "failed"
		message = fmt.Sprintf("close SDK: %v", err)
	}
	t.sample(true)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.State, t.snapshot.FinishedAt = state, time.Now()
	if message != "" {
		t.snapshot.Error = message
	}
}

func (t *Task) waitTurn() bool {
	if t.stop.Err() != nil {
		return false
	}
	rate := t.snapshot.Options.TargetTPS
	if rate <= 0 {
		return true
	}
	t.mu.Lock()
	now := time.Now()
	if t.nextSend.Before(now) {
		t.nextSend = now
	}
	delay := time.Until(t.nextSend)
	t.nextSend = t.nextSend.Add(time.Duration(float64(time.Second) / rate))
	t.mu.Unlock()
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-t.stop.Done():
		return false
	case <-timer.C:
		return t.stop.Err() == nil
	}
}

func (t *Task) worker(ctx context.Context, worker int) {
	for seq := 0; t.waitTurn(); seq++ {
		if t.stop.Err() != nil {
			return
		}
		id := fmt.Sprintf("%s-%d-%d", t.snapshot.ID, worker, seq)
		t.mu.Lock()
		if t.stop.Err() != nil {
			t.mu.Unlock()
			return
		}
		t.pending[id] = time.Now()
		t.snapshot.Sent++
		t.snapshot.InFlight++
		t.snapshot.SDKActive++
		t.mu.Unlock()
		callCtx, cancel := context.WithTimeout(ctx, time.Duration(t.snapshot.Options.TimeoutSeconds)*time.Second)
		timeoutDone := make(chan struct{})
		stopExpiry := context.AfterFunc(callCtx, func() {
			t.record(id, driver.Result{Outcome: driver.Unknown, Error: callCtx.Err().Error()})
			close(timeoutDone)
		})
		result := invoke(t.driver, callCtx, id)
		if !stopExpiry() {
			<-timeoutDone
		}
		if callCtx.Err() != nil {
			result = driver.Result{TxID: result.TxID, Outcome: driver.Unknown, Error: callCtx.Err().Error()}
		}
		t.record(id, result)
		cancel()
		t.mu.Lock()
		t.snapshot.SDKActive--
		t.mu.Unlock()
		// Avoid a tight failure/retry loop when the endpoint is unavailable.
		if result.Outcome != driver.Succeeded {
			timer := time.NewTimer(100 * time.Millisecond)
			select {
			case <-t.stop.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}
}

func invoke(adapter driver.Driver, ctx context.Context, id string) (result driver.Result) {
	defer func() {
		if p := recover(); p != nil {
			result = driver.Result{Outcome: driver.Unknown, Error: fmt.Sprintf("SDK invoke panic: %v", p)}
		}
	}()
	return adapter.Invoke(ctx, id)
}

func (t *Task) record(id string, result driver.Result) {
	t.mu.Lock()
	defer t.mu.Unlock()
	start, exists := t.pending[id]
	if !exists {
		return
	} // Ignore a late result for an already timed-out operation.
	delete(t.pending, id)
	t.snapshot.InFlight--
	if result.Error != "" {
		t.snapshot.Error = result.Error
	}
	switch result.Outcome {
	case driver.Succeeded:
		if result.TxID == "" {
			t.snapshot.Unknown++
			t.snapshot.Error = "SDK returned success without a transaction ID"
			return
		}
		if _, duplicate := t.confirmed[result.TxID]; duplicate {
			t.snapshot.Duplicates++
			return
		}
		t.confirmed[result.TxID] = struct{}{}
		t.snapshot.Succeeded++
		latency := float64(time.Since(start)) / float64(time.Millisecond)
		t.latencySum += latency
		t.snapshot.MeanLatencyMS = t.latencySum / float64(t.snapshot.Succeeded)
		bucket := int(math.Ceil(math.Log2(math.Max(latency, 1))))
		if bucket > 31 {
			bucket = 31
		}
		t.latencies[bucket]++
		threshold := uint64(math.Ceil(float64(t.snapshot.Succeeded) * 0.95))
		var count uint64
		for i, n := range t.latencies {
			count += n
			if count >= threshold {
				t.snapshot.P95LatencyMS = math.Exp2(float64(i))
				break
			}
		}
	case driver.Failed:
		t.snapshot.Failed++
	default:
		t.snapshot.Unknown++
	}
}

func (t *Task) expirePending(message string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.Unknown += uint64(len(t.pending))
	clear(t.pending)
	t.snapshot.InFlight = 0
	if t.snapshot.SDKActive > 0 {
		t.snapshot.Error = message
	}
}

func (t *Task) sample(final bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.snapshot.StartedAt.IsZero() {
		return
	}
	now := time.Now()
	seconds := now.Sub(t.lastSample).Seconds()
	if seconds <= 0 {
		return
	}
	elapsed := now.Sub(t.snapshot.StartedAt).Seconds()
	startSent, startSuccess := t.lastSent, t.lastSuccess
	n := len(t.snapshot.Samples)
	// 结束时不足一秒的尾段并入上一窗口，以总笔数/总时长重算，避免毫秒尾段尖峰。
	// 整场不足一秒且没有前一窗口时，仍按真实时长记录，不虚构一秒窗口。
	merge := final && seconds < 1 && n > 0
	if merge {
		startSeconds := 0.0
		if n > 1 {
			startSeconds = t.snapshot.Samples[n-2].Seconds
		}
		seconds = elapsed - startSeconds
		startSent, startSuccess = t.windowStartSent, t.windowStartSuccess
	}
	sample := Sample{
		Seconds:    elapsed,
		SentRate:   float64(t.snapshot.Sent-startSent) / seconds,
		SuccessTPS: float64(t.snapshot.Succeeded-startSuccess) / seconds,
		Failed:     t.snapshot.Failed, Unknown: t.snapshot.Unknown, InFlight: t.snapshot.InFlight,
	}
	if merge {
		t.snapshot.Samples[n-1] = sample
	} else {
		t.snapshot.Samples = append(t.snapshot.Samples, sample)
	}
	t.windowStartSent, t.windowStartSuccess = startSent, startSuccess
	t.lastSample, t.lastSent, t.lastSuccess = now, t.snapshot.Sent, t.snapshot.Succeeded
}

func closeDriver(adapter driver.Driver) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("SDK cleanup panic: %v", p)
		}
	}()
	return adapter.Close()
}

func (t *Task) SuccessCount() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshot.Succeeded
}
