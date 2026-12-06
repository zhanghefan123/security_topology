package nodestartup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	docker "github.com/docker/docker/client"
	"zhanghefan123/security_topology/api/container_api"
	"zhanghefan123/security_topology/api/multithread"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/nodecontrol"
)

var startupLogger = logger.GetLogger("NODE_STARTUP")

func Prepare(all []*node.AbstractNode, mode string) error {
	if mode != nodeconfig.NetworkStartupStatic && mode != nodeconfig.NetworkStartupConstellation {
		return fmt.Errorf("invalid network startup mode %q", mode)
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return fmt.Errorf("generate network startup ID: %w", err)
	}
	runID := hex.EncodeToString(nonce[:])
	for _, abstract := range all {
		if abstract == nil {
			return fmt.Errorf("cannot prepare network startup for a nil node")
		}
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		if n.Config == nil {
			return fmt.Errorf("%s: missing node configuration for network startup", n.ContainerName)
		}
		if mode == nodeconfig.NetworkStartupStatic && n.Config.Node["lir_dynamic"] == "true" {
			return fmt.Errorf("%s: dynamic LiR requires constellation startup", n.ContainerName)
		}
		if mode == nodeconfig.NetworkStartupConstellation && !types.IsSatellite(n.Type) && n.Type != types.NetworkNodeType_GroundStation {
			return fmt.Errorf("%s: constellation startup requires a satellite or ground station", n.ContainerName)
		}
		startup := &nodeconfig.NetworkStartup{Mode: mode, RunID: runID, WaitTimeoutSeconds: 180, Interfaces: []nodeconfig.StartupInterface{}}
		interfaces := n.Interfaces
		// Ground-satellite interfaces are created later by the position service.
		// They must not gate that service's own startup.
		if mode == nodeconfig.NetworkStartupConstellation && n.Type == types.NetworkNodeType_GroundStation {
			interfaces = nil
		}
		for _, iface := range interfaces {
			if iface == nil {
				return fmt.Errorf("%s: missing startup interface", n.ContainerName)
			}
			ip, _, err := net.ParseCIDR(iface.SourceIpv4Addr)
			if err != nil || ip.To4() == nil {
				return fmt.Errorf("%s %s: invalid startup IPv4 %q", n.ContainerName, iface.IfName, iface.SourceIpv4Addr)
			}
			startup.Interfaces = append(startup.Interfaces, nodeconfig.StartupInterface{Name: iface.IfName, IPv4: iface.SourceIpv4Addr})
		}
		n.Config.NetworkStartup = startup
	}
	return nil
}

func CheckProcesses(client *docker.Client, all []*node.AbstractNode) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return multithread.RunBounded(ctx, "check node processes", func(ctx context.Context, abstract *node.AbstractNode) error {
		if abstract == nil {
			return fmt.Errorf("cannot check a nil startup node")
		}
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		return container_api.CheckContainerProcess(ctx, client, n)
	}, all, multithread.Options{Concurrency: 8, FailurePolicy: multithread.StopOnError}, startupLogger)
}

func startupNodes(all []*node.AbstractNode) ([]*normal_node.NormalNode, error) {
	var result []*normal_node.NormalNode
	for _, abstract := range all {
		if abstract == nil {
			return nil, fmt.Errorf("cannot inspect a nil startup node")
		}
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return nil, err
		}
		if n.Config != nil && n.Config.NetworkStartup != nil {
			result = append(result, n)
		}
	}
	return result, nil
}

func PublishReady(client *docker.Client, all []*node.AbstractNode) error {
	// 配置过程中可能发生退出或重启；发布前再次检查所有节点，但绝不刷新 PID。
	if err := CheckProcesses(client, all); err != nil {
		return err
	}
	nodes, err := startupNodes(all)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		dir := filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, n.ContainerName)
		if err := nodeconfig.PublishNetworkReady(dir, n.ContainerName, n.Config.NetworkStartup.RunID); err != nil {
			return fmt.Errorf("publish network ready for %s: %w", n.ContainerName, err)
		}
	}
	return nil
}

func WaitServices(client *docker.Client, all []*node.AbstractNode) error {
	nodes, err := startupNodes(all)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return multithread.RunBounded(ctx, "wait node services", func(ctx context.Context, n *normal_node.NormalNode) error { return waitNodeService(ctx, client, n) }, nodes,
		multithread.Options{Concurrency: 8, FailurePolicy: multithread.StopOnError}, startupLogger)
}

func waitNodeService(ctx context.Context, client *docker.Client, n *normal_node.NormalNode) error {
	port, err := nodeconfig.TrafficControlPort(n.Config)
	if err != nil || port == 0 {
		return fmt.Errorf("%s: invalid traffic control port (%v)", n.ContainerName, err)
	}
	var last error
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%s: node service readiness: %w; last HTTP error: %v", n.ContainerName, err, last)
		}
		if err := container_api.CheckContainerProcess(ctx, client, n); err != nil {
			return err
		}
		var result struct {
			Name  string `json:"name"`
			RunID string `json:"startup_run_id"`
		}
		last = nodecontrol.Call(ctx, configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress,
			port, n.ContainerName, "/trafficInfo", map[string]any{}, &result)
		if last == nil {
			if result.Name != n.ContainerName || result.RunID != n.Config.NetworkStartup.RunID {
				return fmt.Errorf("%s: service startup identity mismatch (name=%q run_id=%q); update the node image and recreate topology", n.ContainerName, result.Name, result.RunID)
			}
			return container_api.CheckContainerProcess(ctx, client, n)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s: node service readiness: %w; last HTTP error: %v", n.ContainerName, ctx.Err(), last)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func Failure(client *docker.Client, all []*node.AbstractNode, cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// 与任务切片一一对应；每个 worker 只写自己的元素，完成后再汇总。
	indices := make([]int, len(all))
	details := make([]string, len(all))
	for i := range indices {
		indices[i] = i
	}
	diagnosticErr := multithread.RunBounded(ctx, "startup diagnostics", func(ctx context.Context, i int) error {
		if all[i] == nil {
			return fmt.Errorf("cannot inspect nil topology node")
		}
		n, err := all[i].GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		if n.ContainerId == "" {
			return nil
		}
		details[i] = container_api.StartupDiagnostics(ctx, client, n)
		startupLogger.Error(details[i])
		return nil
	}, indices, multithread.Options{Concurrency: 8, FailurePolicy: multithread.ContinueOnError}, startupLogger)
	text := strings.Join(details, "\n")
	if len(text) > 64*1024 {
		text = strings.ToValidUTF8(text[:64*1024], "�") + "\n[HTTP diagnostics truncated; see backend log]"
	}
	if diagnosticErr != nil {
		text += "\ndiagnostic collection incomplete: " + diagnosticErr.Error()
	}
	return fmt.Errorf("%w\nstartup diagnostics:\n%s", cause, text)
}
