package topology

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"zhanghefan123/security_topology/api/container_api"
	"zhanghefan123/security_topology/api/link_api"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/services/etcd"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/lifecycle/steps"
	fsutil "zhanghefan123/security_topology/utils/fs"
	"zhanghefan123/security_topology/utils/process"
)

const (
	StartEtcdService                = "StartEtcdService"
	GenerateNodesVethPairs          = "GenerateNodesVethPairs"
	StartNodeContainers             = "StartNodeContainers"
	CheckNodeProcesses              = "CheckNodeProcesses"
	PublishNetworkReady             = "PublishNetworkReady"
	WaitNodeServices                = "WaitNodeServices"
	SetVethNameSpaces               = "SetVethNameSpaces"
	SetLinkParameters               = "SetLinkParameters"
	SetStaticIPv4Neighbors          = "SetStaticIPv4Neighbors"
	UpdateHosts                     = "UpdateHosts"
	AddDefaultRouteToFirstInterface = "AddDefaultRouteToFirstInterface"
)

// Start 启动
func (t *Topology) Start() error {
	startSteps := []steps.Step{
		{Name: StartEtcdService, Enabled: true, Run: t.StartEtcdService},
		{Name: GenerateNodesVethPairs, Enabled: true, Run: t.GenerateNodesVethPairs},
		{Name: StartNodeContainers, Enabled: true, Run: t.StartNodeContainers},
		{Name: CheckNodeProcesses, Enabled: true, Run: t.checkNodeProcesses},
		// 容器启动后才能将 veth 放入对应的网络命名空间。
		{Name: SetVethNameSpaces, Enabled: true, Run: t.SetVethNamespaces},
		{Name: SetLinkParameters, Enabled: true, Run: t.SetLinkParameters},
		{Name: SetStaticIPv4Neighbors, Enabled: t.TopologyStartParams.PathValidationParams.SecPathMabConfig.Enabled, Run: t.SetStaticIPv4Neighbors},
		{Name: UpdateHosts, Enabled: t.FabricEnabled, Run: t.UpdateHosts},
		{Name: AddDefaultRouteToFirstInterface, Enabled: t.FabricEnabled, Run: t.AddDefaultRouteToFirstInterface},
		{Name: PublishNetworkReady, Enabled: true, Run: t.publishNetworkReady},
		{Name: WaitNodeServices, Enabled: true, Run: t.waitNodeServices},
	}
	if t.chainMakerUsesNativeP2P() {
		startSteps = append(startSteps, steps.Step{Name: WaitChainMakerP2P, Enabled: true, Run: t.waitChainMakerP2P})
	}
	err := t.runSteps("start", startSteps)
	if err != nil {
		return t.startupFailure(fmt.Errorf("topology start error: %w", err))
	}
	return nil
}

func (t *Topology) UpdateHosts() error {
	if _, ok := t.topologyStartSteps[UpdateHosts]; ok {
		topologyLogger.Debugf("UpdateHosts is already running")
		return nil
	}

	// 1. 进行文件的读取
	hostsFilePath := "/etc/hosts"
	data, err := os.ReadFile(hostsFilePath)
	if err != nil {
		return fmt.Errorf("read hosts file failed, %s", err.Error())
	}
	allLines := strings.Split(string(data), "\n")

	// 2. 删除之前由本工具写入的 fabric 映射行 (orderer/peer)，避免残留旧 IP 映射；
	//    只删除形如 "<ip> orderer<id>.example.com" / "<ip> peer<id>.org<id>.example.com" 的行，
	//    不触碰其它包含 example.com 的行
	fabricHostLine := regexp.MustCompile(`^\S+\s+(orderer\d+\.example\.com|peer\d+\.org\d+\.example\.com)\s*$`)
	var newLines []string
	for _, line := range allLines {
		if !fabricHostLine.MatchString(line) {
			newLines = append(newLines, line)
		}
	}

	// 3. 进行 orderer 映射行的添加
	for _, ordererNode := range t.FabricOrdererNodes {
		orderString := fmt.Sprintf("orderer%d.example.com", ordererNode.Id)
		firstIpAddressWithPrefix := ordererNode.Interfaces[0].SourceIpv4Addr
		firstIpAddress := strings.SplitN(firstIpAddressWithPrefix, "/", 2)[0]
		newLines = append(newLines, fmt.Sprintf("%s %s", firstIpAddress, orderString))
	}

	// 4. 进行 peer 映射行的添加
	for _, peerNode := range t.FabricPeerNodes {
		peerString := fmt.Sprintf("peer0.org%d.example.com", peerNode.Id)
		firstIpAddressWithPrefix := peerNode.Interfaces[0].SourceIpv4Addr
		firstIpAddress := strings.SplitN(firstIpAddressWithPrefix, "/", 2)[0]
		newLines = append(newLines, fmt.Sprintf("%s %s", firstIpAddress, peerString))
	}

	// 5. 将所有的行写回文件之中
	newData := strings.Join(newLines, "\n")
	err = fsutil.WriteStringIntoFile(hostsFilePath, newData) // 进行截断式的写入
	if err != nil {
		return fmt.Errorf("write hosts file failed, %s", err.Error())
	}

	t.topologyStartSteps[UpdateHosts] = struct{}{}
	return nil
}

// StartEtcdService 开启 etcd 服务
func (t *Topology) StartEtcdService() error {
	if _, ok := t.topologyStartSteps[StartEtcdService]; ok {
		topologyLogger.Debugf("StartEtcdService is already running")
		return nil
	}

	// 1. 解析配置
	etcdConfig := configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig
	clientPort := etcdConfig.ClientPort
	peerPort := etcdConfig.PeerPort
	dataDir := etcdConfig.DataDir
	etcdName := etcdConfig.EtcdName

	// 2. 根据配置创建节点
	etcdService := etcd.NewEtcdNode(types.NetworkNodeStatus_Logic, clientPort, peerPort, dataDir, etcdName)

	// 3. 配置
	t.etcdService = etcdService

	// 4. 创建抽象节点
	t.abstractEtcdService = node.NewAbstractNode(types.NetworkNodeType_EtcdService, t.etcdService, nil)

	// 5. 进行容器的创建和启动
	containerCreateParameter := &container_api.ContainerCreateParameter{
		AbstractNode: t.abstractEtcdService,
	}
	err := container_api.CreateContainer(context.Background(), t.client, containerCreateParameter)
	if err != nil {
		return fmt.Errorf("create etcd container failed, %s", err.Error())
	}
	err = container_api.StartContainer(context.Background(), t.client, t.abstractEtcdService)
	if err != nil {
		return fmt.Errorf("start etcd container failed, %s", err.Error())
	}

	t.topologyStartSteps[StartEtcdService] = struct{}{}
	topologyLogger.Debugf("execute start etcd service")

	return nil
}

// GenerateNodesVethPairs 进行节点之间的 veth pairs 的生成
func (t *Topology) GenerateNodesVethPairs() error {
	if _, ok := t.topologyStartSteps[GenerateNodesVethPairs]; ok {
		topologyLogger.Debugf("GenerateNodesVethPairs is already running")
		return nil
	}
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.LinkSetup
	if err := link_api.GenerateVethPairs(context.Background(), t.Links, settings, nil); err != nil {
		return err
	}
	t.topologyStartSteps[GenerateNodesVethPairs] = struct{}{}
	return nil
}

// StartNodeContainers 启动节点容器
func (t *Topology) StartNodeContainers() error {
	if _, ok := t.topologyStartSteps[StartNodeContainers]; ok {
		topologyLogger.Debugf("StartNodeContainers is already running")
		return nil
	}
	if err := t.prepareNetworkStartup(); err != nil {
		return err
	}
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.ContainerStart
	if err := container_api.StartContainers(context.Background(), "start nodes", t.client, t.AllAbstractNodes, settings); err != nil {
		return err
	}
	t.topologyStartSteps[StartNodeContainers] = struct{}{}
	return nil
}

// SetVethNamespaces 设置 veth 命名空间
func (t *Topology) SetVethNamespaces() error {
	if _, ok := t.topologyStartSteps[SetVethNameSpaces]; ok {
		topologyLogger.Debugf("SetVethNameSpaces is already running")
		return nil
	}
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.LinkSetup
	if err := link_api.SetVethNamespaces(context.Background(), t.AllAbstractNodes, settings); err != nil {
		return err
	}
	t.topologyStartSteps[SetVethNameSpaces] = struct{}{}
	return nil
}

// SetLinkParameters 进行链路属性的设置
func (t *Topology) SetLinkParameters() error {
	if _, ok := t.topologyStartSteps[SetLinkParameters]; ok {
		topologyLogger.Debugf("SetLinkParameters is already running")
		return nil
	}
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.LinkSetup
	if err := link_api.SetLinkParameters(context.Background(), t.Links, settings); err != nil {
		return err
	}
	t.topologyStartSteps[SetLinkParameters] = struct{}{}
	return nil
}

// SetStaticIPv4Neighbors 必须在拓扑报告就绪之前成功，覆盖全部候选链路及反向 ACK。
// 组内复用网络命名空间时保留映射；销毁接口时由内核一并回收。
func (t *Topology) SetStaticIPv4Neighbors() error {
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.LinkSetup
	if err := link_api.SetPermanentIPv4Neighbors(context.Background(), t.Links, settings); err != nil {
		return err
	}
	t.topologyStartSteps[SetStaticIPv4Neighbors] = struct{}{}
	return nil
}

func (t *Topology) AddDefaultRouteToFirstInterface() error {
	if _, ok := t.topologyStartSteps[AddDefaultRouteToFirstInterface]; ok {
		topologyLogger.Debugf("Add default route is already running")
		return nil
	}

	// 只需要创建到 peer 以及到第一个 orderer 的路由即可 (一定要等路由收敛之后再安装链码)
	// ----------------------------------------------------------------
	for _, abstractNode := range t.FabricPeerAbstractNodes {
		normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		firstInterface := normalNode.Interfaces[0]
		addRouteCommand := fmt.Sprintf("add -host %s gw %s", strings.SplitN(firstInterface.SourceIpv4Addr, "/", 2)[0], normalNode.DockerZeroNetworkAddress)
		topologyLogger.Debug(addRouteCommand)
		err = process.Command("route", strings.Split(addRouteCommand, " "))
		if err != nil {
			return fmt.Errorf("add default route failed: %w", err)
		}
	}
	// ----------------------------------------------------------------

	t.topologyStartSteps[AddDefaultRouteToFirstInterface] = struct{}{}
	topologyLogger.Debugf("execute add default route")
	return nil
}
