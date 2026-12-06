package create_apis

import (
	"context"
	"fmt"
	"github.com/docker/docker/api/types/container"
	docker "github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"path/filepath"
	"strconv"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// CreateChainMakerNode 创建长安链容器
func CreateChainMakerNode(ctx context.Context, client *docker.Client, chainMakerNode *nodes.ChainmakerNode, graphNodeId int) error {
	// 1. 检查状态
	if chainMakerNode.Status != types.NetworkNodeStatus_Logic {
		return fmt.Errorf("consensus node not in logic status cannot create")
	}

	// 2. 创建 sysctls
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

	// 3. 获取配置
	chainMakerConfig := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams
	simulationDir := configs.TopConfiguration.PathConfig.ConfigGeneratePath
	nodeDir := filepath.Join(simulationDir, chainMakerNode.ContainerName)
	enableFrr := configs.TopConfiguration.StartTopologyParams.NetworkConfig.EnableFrr
	run := configs.TopConfiguration.StartTopologyParams.ChainMakerRuntime
	if err := run.RequireReady(); err != nil {
		return err
	}
	runNode, err := run.Node(chainMakerNode.Id)
	if err != nil {
		return err
	}
	webPort := configs.TopConfiguration.StartTopologyParams.ServicesConfig.WebConfig.StartPort + graphNodeId
	blockchainConfig := configs.TopConfiguration.StartTopologyParams.BlockChainParams
	// Only an explicit P2P carrier selection enables the unified network process.
	selection := configs.TopConfiguration.StartTopologyParams.NetworkConfig.Protocols
	nativeP2P := selection.UsesNativeChainMakerP2P()
	controlPort := 0
	if nativeP2P {
		if chainMakerNode.Config == nil || chainMakerNode.Config.Node["chainmaker_p2p"] != selection.ChainMakerP2P {
			return fmt.Errorf("ChainMaker %s node configuration is missing or inconsistent", selection.ChainMakerP2P)
		}
		controlPort, err = nodeconfig.TrafficControlPort(chainMakerNode.Config)
		if err != nil {
			return fmt.Errorf("ChainMaker traffic control port: %w", err)
		}
		if controlPort == 0 {
			return fmt.Errorf("ChainMaker traffic control service is not configured")
		}
		if controlPort == webPort || controlPort == chainMakerConfig.RpcStartPort+chainMakerNode.Id-1 ||
			controlPort == chainMakerConfig.P2pStartPort+chainMakerNode.Id-1 {
			return fmt.Errorf("ChainMaker network control port collides with an application port")
		}
		p2pPort := chainMakerConfig.P2pStartPort + chainMakerNode.Id - 1
		if p2pPort == webPort || p2pPort == chainMakerConfig.RpcStartPort+chainMakerNode.Id-1 {
			return fmt.Errorf("ChainMaker P2P port collides with RPC or Web port")
		}
		if err := writeNodeConfig(nodeDir, chainMakerNode.Config); err != nil {
			return err
		}
		enableFrr = false // The unified network worker owns FRR; Zeusnet must not start it twice.
	}

	// 4. 创建容器卷映射
	volumes := []string{
		fmt.Sprintf("%s:%s", nodeDir, fmt.Sprintf("/configuration/%s", chainMakerNode.ContainerName)),

		fmt.Sprintf("%s:%s",
			runNode.Config,
			fmt.Sprintf("/chainmaker-go/config/wx-org%d.chainmaker.org", chainMakerNode.Id)),

		fmt.Sprintf("%s:%s",
			runNode.Data,
			"/chainmaker-go/data"),

		fmt.Sprintf("%s:%s",
			runNode.Log,
			"/chainmaker-go/log"),
	}

	// 5. 配置环境变量
	envs := []string{
		"ENABLE_NODE_TELEMETRY=false",
		fmt.Sprintf("%s=%d", "NODE_ID", chainMakerNode.Id),
		fmt.Sprintf("%s=%s", "CONTAINER_NAME", chainMakerNode.ContainerName),
		fmt.Sprintf("%s=%t", "ENABLE_FRR", enableFrr),
		fmt.Sprintf("%s=%s", "INTERFACE_NAME", fmt.Sprintf("%s%d_idx%d", types.GetPrefix(chainMakerNode.Type), chainMakerNode.Id, 1)),
		fmt.Sprintf("%s=%s", "LISTEN_ADDR", chainMakerNode.Interfaces[0].SourceIpv4Addr),
		fmt.Sprintf("%s=%d", "DDOS_WARNING_RATE", blockchainConfig.BasicBlockChainParmas.DdosWarningRate),
		fmt.Sprintf("%s=%t", "ENABLE_DEFENCE", chainMakerConfig.EnableDefence),
		fmt.Sprintf("%s=%d", "CHECK_DDOS_PERIOD", chainMakerConfig.CheckDdosPeriod),
		fmt.Sprintf("%s=%d", "BLOCKS_PER_PROPOSER", chainMakerConfig.BlocksPerProposer),
		fmt.Sprintf("%s=%s", "ETCD_LISTEN_ADDR", configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress),
		fmt.Sprintf("%s=%d", "ETCD_LISTEN_PORT", configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig.ClientPort),
		fmt.Sprintf("%s=%d", "WEB_SERVER_LISTEN_PORT", webPort),
		fmt.Sprintf("%s=%t", "RESEND_SYNC", configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.ResendSync),
		fmt.Sprintf("%s=%d", "TICK_INTERVAL_MS", configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.TickIntervalMs),
		fmt.Sprintf("%s=%d", "BATCH_SIZE_FROM_ONE_NODE", configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.BatchSizeFromOneNode),
		fmt.Sprintf("%s=%d", "BLOCK_REQ_TIMEOUT", configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.BlockReqTimeout),
		fmt.Sprintf("%s=%t", "ENABLE_BLACKLIST", configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.EnableBlackList),
		//fmt.Sprintf("%s=%d", "CHAINMAKER_NODE_COUNT", len(topology.TopologyInstance.ChainmakerNodes)),
	}
	if nativeP2P {
		envs = append(envs, "NODE_ROLE=chainmaker", "NODE_CONFIG_PATH=/configuration/"+chainMakerNode.ContainerName+"/"+nodeconfig.FileName)
	}

	// 6. 资源限制
	/*
		cpuLimit := configs.TopConfiguration.StartTopologyParams.ResourcesConfig.CpuLimit
		memoryLimit := configs.TopConfiguration.StartTopologyParams.ResourcesConfig.MemoryLimit
		resourcesLimit := container.Resources{
			NanoCPUs: int64(cpuLimit * 1e9),
			Memory:   int64(memoryLimit * 1024 * 1024), // memoryLimit 的单位是 MB
		}
	*/

	// 7. 创建端口映射
	rpcPort := nat.Port(fmt.Sprintf("%d/tcp", chainMakerConfig.RpcStartPort+chainMakerNode.Id-1))
	webServerPort := nat.Port(fmt.Sprintf("%d/tcp", webPort))

	exposedPorts := nat.PortSet{
		rpcPort:       {},
		webServerPort: {},
	}

	portBindings := nat.PortMap{
		rpcPort: []nat.PortBinding{
			{
				HostIP:   "0.0.0.0",
				HostPort: rpcPort.Port(),
			},
		},
		webServerPort: []nat.PortBinding{
			{
				HostIP:   "0.0.0.0",
				HostPort: webServerPort.Port(),
			},
		},
	}
	if nativeP2P {
		port := nat.Port(fmt.Sprintf("%d/tcp", controlPort))
		exposedPorts[port] = struct{}{}
		portBindings[port] = []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: strconv.Itoa(controlPort)}}
	}

	// 8. 创建容器配置
	containerConfig := &container.Config{
		Labels:       map[string]string{"security_topology.chainmaker.run_id": run.ID, "security_topology.chainmaker.run_dir": run.Root},
		Image:        configs.TopConfiguration.StartTopologyParams.ImagesConfig.ChainMakerNodeImageName,
		Tty:          true,
		Env:          envs,
		ExposedPorts: exposedPorts,
		Cmd: []string{
			"./chainmaker",
			"start",
			"-c",
			fmt.Sprintf("../config/wx-org%d.chainmaker.org/chainmaker.yml", chainMakerNode.Id),
		},
	}
	if nativeP2P {
		stopTimeout := 60
		containerConfig.StopTimeout = &stopTimeout
		// 显式要求新入口，旧镜像缺少运行时时直接失败，不能悄悄启动普通 IP 业务。
		containerConfig.Entrypoint = []string{"python", "/lir_node/chainmaker_start.py"}
	}

	// 8. hostConfig
	hostConfig := &container.HostConfig{
		// 容器数据卷映射
		Binds:        volumes,
		CapAdd:       []string{"NET_ADMIN"},
		Privileged:   true,
		Sysctls:      sysctls,
		PortBindings: portBindings,
		//Resources:    resourcesLimit,
	}

	// 9. 进行容器的创建
	response, err := createContainer(ctx, client, containerConfig, hostConfig, chainMakerNode.ContainerName)
	if err != nil {
		return fmt.Errorf("create consensus node failed %v", err)
	}

	chainMakerNode.ContainerId = response.ID

	// 10. 状态转换
	chainMakerNode.Status = types.NetworkNodeStatus_Created

	return nil
}
