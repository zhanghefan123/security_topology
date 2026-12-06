package etcd_api

import (
	"context"
	"fmt"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// NewEtcdClient 创建新的 etcd client
func NewEtcdClient(listenAddr string, listenPort int) (*clientv3.Client, error) {
	endPoint := fmt.Sprintf("%s:%d", listenAddr, listenPort)
	cli, err := clientv3.New(clientv3.Config{
		Endpoints: []string{endPoint},
	})
	if err != nil {
		return nil, fmt.Errorf("create etcd client failed: %w", err)
	}
	return cli, nil
}

// WaitReady requires a successful linearizable read, so a listening socket
// alone does not count as readiness. The probe never writes a marker key.
func WaitReady(ctx context.Context, client *clientv3.Client) error {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := client.Get(probeCtx, "/security_topology/readiness", clientv3.WithCountOnly())
		cancel()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for etcd readiness (last probe: %v): %w", err, ctx.Err())
		case <-ticker.C:
		}
	}
}
