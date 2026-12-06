package etcd_api

import (
	"context"
	"fmt"
	"sync"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// Entry is an ordinary Put without a lease or previous-value response.
type Entry struct {
	Key   string
	Value string
}

type BatchOptions struct {
	MaxOps      int `json:"max_ops" mapstructure:"max_ops"`
	MaxBytes    int `json:"max_bytes" mapstructure:"max_bytes"`
	Concurrency int `json:"concurrency" mapstructure:"concurrency"`
}

// Normalized supplies defaults for omitted settings and keeps requests below
// etcd's default limits. MaxBytes includes a conservative protobuf overhead.
func (o BatchOptions) Normalized() (BatchOptions, error) {
	if o.MaxOps == 0 {
		o.MaxOps = 64
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 512 * 1024
	}
	if o.Concurrency == 0 {
		o.Concurrency = 4
	}
	if o.MaxOps < 1 || o.MaxOps > 128 {
		return o, fmt.Errorf("etcd write_batch.max_ops must be between 1 and 128")
	}
	if o.MaxBytes < 1024 || o.MaxBytes > 1024*1024 {
		return o, fmt.Errorf("etcd write_batch.max_bytes must be between 1024 and 1048576")
	}
	if o.Concurrency < 1 || o.Concurrency > 16 {
		return o, fmt.Errorf("etcd write_batch.concurrency must be between 1 and 16")
	}
	return o, nil
}

// PutBatches writes independent keys in bounded concurrent transactions. Only
// each batch is atomic; callers must not publish readiness until all succeed.
// On failure it cancels and joins all workers before returning to the caller.
func PutBatches(ctx context.Context, client *clientv3.Client, entries []Entry, options BatchOptions) (int, error) {
	options, err := options.Normalized()
	if err != nil {
		return 0, err
	}
	var batches [][]clientv3.Op
	var batch []clientv3.Op
	batchBytes := 0
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.Key == "" {
			return 0, fmt.Errorf("empty etcd key")
		}
		if _, exists := seen[entry.Key]; exists {
			return 0, fmt.Errorf("duplicate etcd key %q cannot be written concurrently", entry.Key)
		}
		seen[entry.Key] = struct{}{}
		// For a plain Put below 1 MiB, 32 bytes cover the key/value length
		// prefixes and the enclosing RequestOp/TxnRequest field overhead.
		size := len(entry.Key) + len(entry.Value) + 32
		if size > options.MaxBytes {
			return 0, fmt.Errorf("etcd entry %q needs %d bytes, batch limit is %d", entry.Key, size, options.MaxBytes)
		}
		if len(batch) > 0 && (len(batch) == options.MaxOps || batchBytes+size > options.MaxBytes) {
			batches = append(batches, batch)
			batch = nil
			batchBytes = 0
		}
		batch = append(batch, clientv3.OpPut(entry.Key, entry.Value))
		batchBytes += size
	}
	if len(batch) > 0 {
		batches = append(batches, batch)
	}
	if len(batches) == 0 {
		return 0, ctx.Err()
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan int)
	var workers sync.WaitGroup
	var firstError sync.Once
	var writeErr error
	for i := 0; i < min(options.Concurrency, len(batches)); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					return
				}
				if _, err := client.Txn(ctx).Then(batches[index]...).Commit(); err != nil {
					firstError.Do(func() {
						writeErr = fmt.Errorf("write etcd batch %d/%d: %w", index+1, len(batches), err)
						cancel()
					})
					return
				}
			}
		}()
	}
dispatch:
	for index := range batches {
		select {
		case jobs <- index:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(jobs)
	workers.Wait()
	if writeErr != nil {
		return 0, writeErr
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return len(batches), nil
}
