package create_apis

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/docker/docker/api/types/container"
	docker "github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// createUnifiedNode preserves the physical node identity while sharing one runtime.
func createUnifiedNode(ctx context.Context, client *docker.Client, n *normal_node.NormalNode, role string) error {
	if n.Status != types.NetworkNodeStatus_Logic {
		return fmt.Errorf("%s is not in logic status", n.ContainerName)
	}
	if n.Config == nil || n.Config.Node["container_name"] != n.ContainerName {
		return fmt.Errorf("node configuration identity mismatch for %s", n.ContainerName)
	}
	graphID, err := strconv.Atoi(n.Config.Node["graph_node_id"])
	if err != nil || graphID < 1 {
		return fmt.Errorf("invalid graph node ID for %s", n.ContainerName)
	}
	port, err := nodeconfig.TrafficControlPort(n.Config)
	if err != nil {
		return err
	}
	if port == 0 {
		return fmt.Errorf("traffic service is not configured for %s", n.ContainerName)
	}
	n.Config.Node["node_role"] = role
	nodeDir := filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, n.ContainerName)
	if err := writeNodeConfig(nodeDir, n.Config); err != nil {
		return err
	}
	containerDir := "/configuration/" + n.ContainerName
	volumes := []string{nodeDir + ":" + containerDir}
	if n.Config.Node["enable_native_protocols"] == "true" {
		// 与后端工作目录中的结果导出位置一致，允许不同主机使用不同项目根目录。
		resultDir, err := filepath.Abs("final_result")
		if err != nil {
			return fmt.Errorf("resolve result directory: %w", err)
		}
		volumes = append(volumes, "/dev:/dev", resultDir+":/result")
	}
	httpPort := nat.Port(fmt.Sprintf("%d/tcp", port))
	containerConfig := &container.Config{
		Image:        configs.TopConfiguration.StartTopologyParams.ImagesConfig.LirNodeImageName,
		Tty:          true,
		Env:          []string{"NODE_ROLE=" + role, "NODE_CONFIG_PATH=" + containerDir + "/" + nodeconfig.FileName},
		ExposedPorts: nat.PortSet{httpPort: {}},
	}
	hostConfig := &container.HostConfig{
		Binds: volumes, CapAdd: []string{"NET_ADMIN", "SYS_ADMIN"}, Privileged: true,
		PortBindings: nat.PortMap{httpPort: []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: strconv.Itoa(port)}}},
		Sysctls: map[string]string{
			"net.ipv4.ip_forward": "1", "net.ipv4.conf.all.forwarding": "1",
			"net.ipv4.conf.all.rp_filter":        "0",
			"net.ipv6.conf.default.disable_ipv6": "0", "net.ipv6.conf.all.disable_ipv6": "0",
			"net.ipv6.conf.all.forwarding": "1", "net.ipv6.conf.default.seg6_enabled": "1",
			"net.ipv6.conf.eth0.seg6_enabled": "1", "net.ipv6.conf.lo.seg6_enabled": "1",
			"net.ipv6.conf.all.seg6_enabled": "1", "net.ipv6.seg6_flowlabel": "1",
			"net.ipv6.conf.all.keep_addr_on_down": "1", "net.ipv6.route.skip_notify_on_dev_down": "1",
		},
	}
	response, err := createContainer(ctx, client, containerConfig, hostConfig, n.ContainerName)
	if err != nil {
		return fmt.Errorf("create %s (%s): %w", n.ContainerName, role, err)
	}
	n.ContainerId, n.Status = response.ID, types.NetworkNodeStatus_Created
	return nil
}
