package create_apis

import (
	"context"
	"fmt"
	"github.com/docker/docker/api/types/container"
	docker "github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"path/filepath"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/logger"
)

// CreateFiscoBcosNode 创建 FiscoBcosNode 容器的代码
func CreateFiscoBcosNode(ctx context.Context, client *docker.Client, fiscoBcosNode *nodes.FiscoBcosNode, graphNodeId int) error {
	if fiscoBcosNode.Status != types.NetworkNodeStatus_Logic {
		return fmt.Errorf("fisco bcos node not in logic status cannot create")
	}

	// 2 创建 sysctls
	sysctls := map[string]string{
		// ipv4 的相关网络配置
		"net.ipv4.ip_forward":          "1",
		"net.ipv4.conf.all.forwarding": "1",

		// ipv6 的相关网络配置
		"net.ipv6.conf.default.disable_ipv6":     "0",
		"net.ipv6.conf.all.disable_ipv6":         "0",
		"net.ipv6.conf.all.forwarding":           "1",
		"net.ipv6.conf.default.seg6_enabled":     "1",
		"net.ipv6.conf.eth0.seg6_enabled":        "1",
		"net.ipv6.conf.lo.seg6_enabled":          "1",
		"net.ipv6.conf.all.seg6_enabled":         "1",
		"net.ipv6.conf.all.keep_addr_on_down":    "1",
		"net.ipv6.route.skip_notify_on_dev_down": "1",
		"net.ipv4.conf.all.rp_filter":            "0",
		"net.ipv6.seg6_flowlabel":                "1",
	}

	// 3. 创建容器卷映射
	examplePath := configs.TopConfiguration.PathConfig.FiscoBcosExamplePath
	simulationDir := configs.TopConfiguration.PathConfig.ConfigGeneratePath
	selfDefinedNodeDir := filepath.Join(simulationDir, fiscoBcosNode.ContainerName)
	originalNodePath := filepath.Join(examplePath, fmt.Sprintf("nodes/127.0.0.1/node%d/", fiscoBcosNode.Id-1))

	volumes := []string{
		fmt.Sprintf("%s:%s", selfDefinedNodeDir, fmt.Sprintf("/configuration/%s", fiscoBcosNode.ContainerName)),
		fmt.Sprintf("%s:%s", originalNodePath, fmt.Sprintf("/data")),
	}

	// 4. 配置环境变量
	enableFrr := configs.TopConfiguration.StartTopologyParams.NetworkConfig.EnableFrr
	// Consensus settings are generated into /data/config.ini and config.genesis.
	envs := []string{
		fmt.Sprintf("CONTAINER_NAME=%s", fiscoBcosNode.ContainerName),
		fmt.Sprintf("ENABLE_FRR=%t", enableFrr),
		fmt.Sprintf("ETCD_LISTEN_ADDR=%s", configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress),
		fmt.Sprintf("ETCD_LISTEN_PORT=%d", configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig.ClientPort),
	}

	// 5. 资源限制
	//cpuLimit := 5
	//memoryLimit := 2 * 1024
	//resourcesLimit := container.Resources{
	//	NanoCPUs: int64(cpuLimit * 1e9),
	//	Memory:   int64(memoryLimit * 1024 * 1024),
	//}

	// 6. 端口映射 (现在暂时没有端口映射)
	rpcStartPort := configs.TopConfiguration.StartTopologyParams.BlockChainParams.FiscoBcosParams.RpcStartPort
	logger.GetLogger("CONTAINER").Debugf("rpc port=%d", rpcStartPort+fiscoBcosNode.Id-1)
	rpcPort := nat.Port(fmt.Sprintf("%d/tcp", rpcStartPort+fiscoBcosNode.Id-1))

	exposedPorts := nat.PortSet{
		rpcPort: {},
	}

	portBindings := nat.PortMap{
		rpcPort: []nat.PortBinding{
			{
				HostIP:   "0.0.0.0",
				HostPort: fmt.Sprintf("%d", rpcStartPort+fiscoBcosNode.Id-1),
			},
		},
	}

	// 7. 创建容器配置
	//错误的 path -> 认为是宿主机路径下的配置文件
	/*
		    pathToConfigIni := filepath.Join(examplePath, fmt.Sprintf("nodes/127.0.0.1/node%d/config.ini", fiscoBcosNode.Id-1))
			pathToGenesis := filepath.Join(examplePath, fmt.Sprintf("nodes/127.0.0.1/node%d/config.genesis", fiscoBcosNode.Id-1))
	*/
	containerConfig := &container.Config{
		Image:        configs.TopConfiguration.StartTopologyParams.ImagesConfig.FiscoBcosImageName,
		Tty:          true,
		Env:          envs,
		ExposedPorts: exposedPorts,
		WorkingDir:   "/data",                                                                           // 对应于 -w=/data
		Cmd:          []string{"/usr/local/bin/fisco-bcos", "-c", "config.ini", "-g", "config.genesis"}, // 这两个配置文件的路径都是容器内的
	}

	// 8. hostConfig
	var hostConfig *container.HostConfig
	hostConfig = &container.HostConfig{
		// 容器数据卷映射
		Binds:        volumes,
		CapAdd:       []string{"NET_ADMIN"},
		Privileged:   true,
		Sysctls:      sysctls,
		PortBindings: portBindings,
		//NetworkMode:  "host", // 对应于 --network=host
	}
	logger.GetLogger("CONTAINER").Debug("no resource limit")

	// 9. 进行容器的创建
	response, err := createContainer(ctx, client, containerConfig, hostConfig, fiscoBcosNode.ContainerName)
	if err != nil {
		return fmt.Errorf("create fisco bcos failed %v", err)
	}

	// 10. 设置创建后分配的 id
	fiscoBcosNode.ContainerId = response.ID

	// 11. 状态转换
	fiscoBcosNode.Status = types.NetworkNodeStatus_Created

	return nil
}
