package multithread

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"

	"zhanghefan123/security_topology/utils/terminal"
)

type TaskFunc[T any] func(ctx context.Context, object T) error

type FailurePolicy uint8

const (
	StopOnError FailurePolicy = iota
	ContinueOnError
)

type Options struct {
	Concurrency   int
	FailurePolicy FailurePolicy
}

// RunBounded shares one bounded scheduler between startup and cleanup.
// StopOnError stops dispatch only: in-flight tasks retain the caller's context
// and are joined before returning, so rollback cannot race their local updates.
// Caller cancellation stops dispatch and reaches context-aware operations.
// Noninterruptible operations must still return before this function returns.
func RunBounded[T any](ctx context.Context, description string, task TaskFunc[T], objects []T, options Options, log *logrus.Entry) error {
	if options.Concurrency < 1 {
		return fmt.Errorf("batch concurrency must be positive")
	}
	if options.FailurePolicy != StopOnError && options.FailurePolicy != ContinueOnError {
		return fmt.Errorf("unknown batch failure policy %d", options.FailurePolicy)
	}
	limit := min(options.Concurrency, len(objects))
	log = log.WithField("batch", description)
	log.Debugf("batch started items=%d concurrency=%d", len(objects), limit)
	started := time.Now()
	bar := terminal.NewProgressBar(len(objects), description)
	dispatchCtx, stopDispatch := context.WithCancel(ctx)
	defer stopDispatch()
	jobs := make(chan int)
	var workers sync.WaitGroup
	var completed, failed atomic.Int64
	// Each input index has one writer; read only after all workers have joined.
	taskErrors := make([]error, len(objects))
	for i := 0; i < limit; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				if dispatchCtx.Err() != nil {
					return
				}
				if err := task(ctx, objects[index]); err != nil {
					taskErrors[index] = fmt.Errorf("%s item[%d]: %w", description, index, err)
					failed.Add(1)
					if options.FailurePolicy == StopOnError {
						stopDispatch()
					}
					log.WithError(err).WithField("index", index).Debug("batch item failed")
				} else {
					completed.Add(1)
					log.WithField("index", index).Debug("batch item completed")
				}
				terminal.Add(bar, 1)
			}
		}()
	}
dispatch:
	for index := range objects {
		if dispatchCtx.Err() != nil {
			break
		}
		select {
		case jobs <- index:
		case <-dispatchCtx.Done():
			break dispatch
		}
	}
	close(jobs)
	workers.Wait()
	if terminal.Enabled() && bar.IsFinished() {
		fmt.Println()
	}
	skipped := int64(len(objects)) - completed.Load() - failed.Load()
	log.Infof("batch finished items=%d completed=%d failed=%d skipped=%d concurrency=%d elapsed=%s",
		len(objects), completed.Load(), failed.Load(), skipped, limit, time.Since(started).Round(time.Millisecond))
	// Do not report successful cleanup when a deadline left work unattempted.
	if err := ctx.Err(); err != nil {
		taskErrors = append(taskErrors, fmt.Errorf("%s canceled: %w", description, err))
	}
	return errors.Join(taskErrors...)
}
