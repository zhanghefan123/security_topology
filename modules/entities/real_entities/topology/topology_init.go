package topology

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/c-robinson/iplib/v2"

	"zhanghefan123/security_topology/api/linux_tc_api"
	"zhanghefan123/security_topology/api/route"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/chain_prepares/chainmaker_prepare"
	"zhanghefan123/security_topology/modules/chain_prepares/fabric_prepare"
	"zhanghefan123/security_topology/modules/chain_prepares/fisco_bcos_prepare"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/intf"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/lifecycle/steps"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
	fsutil "zhanghefan123/security_topology/utils/fs"
	"zhanghefan123/security_topology/utils/network"
)

const (
	GenerateChainMakerConfig                            = "GenerateChainMakerConfig"                            // 生成长安链配置
	GenerateFabricConfig                                = "GenerateFabricConfig"                                // 生成 fabric 配置
	GenerateFiscoBcosConfig                             = "GenerateFiscoBcosConfig"                             // 生成 fisco bcos 配置
	GenerateNodes                                       = "GenerateNodes"                                       // 生成节点
	GenerateSubnets                                     = "GenerateSubnets"                                     // 创建子网
	GenerateLinks                                       = "GenerateISLs"                                        // 生成链路
	GenerateFrrConfigurationFiles                       = "GenerateFrrConfigurationFiles"                       // 生成 frr 配置
	GenerateAddressMapping                              = "GenerateAddressMapping"                              // 生成容器名 -> 地址的映射
	GeneratePortMapping                                 = "GeneratePortMapping"                                 // 生成容器名 -> 端口的映射
	CalculateAndWriteSegmentRoutes                      = "CalculateAndWriteSegmentRoutes"                      // 生成 srv6 路由文件
	CalculateAndWriteLiRRoutes                          = "CalculateAndWriteLiRRoutes"                          // 生成 path_validation 路由文件
	GenerateFabricNodeIDtoAddressMapping                = "GenerateFabricNodeIDtoAddressMapping"                // 生成从 fabric 节点 id 到对应的 ip 地址的映射文件
	GenerateChainMakerIDtoNameMapping                   = "GenerateChainMakerIDtoNameMapping"                   // 生成从 id 到 name 的映射
	GenerateAtlasSegmentsAndOutputLinkIdentifiers       = "GenerateAtlasSegmentsAndOutputLinkIdentifiers"       // 生成 atlas 多路径的分段
	GenerateMultipathSelirPathsAndOutputLinkIdentifiers = "GenerateMultipathSelirPathsAndOutputLinkIdentifiers" // 生成 multipath_selir 多路径
)

// Init 进行初始化
func (t *Topology) Init() error {
	if configs.TopConfiguration.StartTopologyParams.NetworkConfig.UsesControllerSRv6() {
		return fmt.Errorf("srv6_routing_mode=controller is currently supported by constellations; use static for a regular topology")
	}

	// 1. GenerateNodes 需要单独执行是因为其会更新 t.ChainMakerEnabled / t.FabricEnabled / t.FiscoBcosEnabled
	err := t.GenerateNodes()
	if err != nil {
		return fmt.Errorf("generate nodes failed: %w", err)
	}

	var enableUnicast = false
	var enableAtlas = false
	var enableMultipathSelir = false
	onDemand := t.TopologyStartParams.NetworkConfig.Protocols != nil && t.TopologyStartParams.NetworkConfig.Protocols.MultipathOnDemand
	if configs.TopConfiguration.StartTopologyParams.PathValidationParams.BasicConfig.TransmissionType == (int)(types.TransmissionType_MULTIPATH) {
		if configs.TopConfiguration.StartTopologyParams.PathValidationParams.MultipathConfig.MultipathRoutingType == (int)(types.MultipathRoutingType_Atlas) {
			enableAtlas = true
		} else if configs.TopConfiguration.StartTopologyParams.PathValidationParams.MultipathConfig.MultipathRoutingType == (int)(types.MultipathRoutingType_MultipathSelir) {
			enableMultipathSelir = true
		} else {
			topologyLogger.Warn("unsupported specific multipath protocol")
		}
	} else {
		enableUnicast = true
	}

	initSteps := []steps.Step{
		{Name: GenerateSubnets, Enabled: true, Run: t.GenerateSubnets},
		{Name: GenerateLinks, Enabled: true, Run: t.GenerateLinks},
		{Name: GenerateFrrConfigurationFiles, Enabled: true, Run: t.GenerateFrrConfigurationFiles},
		{Name: GenerateChainMakerConfig, Enabled: t.ChainMakerEnabled, Run: t.GenerateChainMakerConfig},
		{Name: GenerateFabricConfig, Enabled: t.FabricEnabled, Run: t.GenerateFabricConfig},
		{Name: GenerateFabricNodeIDtoAddressMapping, Enabled: t.FabricEnabled, Run: t.GenerateFabricNodeIDtoAddressMapping},
		{Name: GenerateFiscoBcosConfig, Enabled: t.FiscoBcosEnabled, Run: t.GenerateFiscoBcosConfig},
		{Name: GenerateAddressMapping, Enabled: true, Run: t.GenerateAddressMapping},
		{Name: GeneratePortMapping, Enabled: true, Run: t.GeneratePortMapping},
		{Name: CalculateAndWriteSegmentRoutes, Enabled: true, Run: t.CalculateAndWriteSegmentRoutes},
		{Name: GenerateChainMakerIDtoNameMapping, Enabled: t.ChainMakerEnabled, Run: t.GenerateChainMakerIDtoNameMapping},
		{Name: CalculateAndWriteLiRRoutes, Enabled: enableUnicast, Run: t.CalculateAndWriteLiRRoutes},
		{Name: GenerateAtlasSegmentsAndOutputLinkIdentifiers, Enabled: enableAtlas && !onDemand, Run: t.GenerateAtlasSegmentsAndOutputLinkIdentifiers},
		{Name: GenerateMultipathSelirPathsAndOutputLinkIdentifiers, Enabled: enableMultipathSelir && !onDemand, Run: t.GenerateMultipathSelirPathsAndOutputLinkIdentifiers},
	}

	err = t.runSteps("init", initSteps)
	if err != nil {
		// 所有的错误都添加了完整的上下文信息并在这里进行打印
		return fmt.Errorf("topology init failed: %w", err)
	}
	return nil
}

// GenerateNodes 进行节点的生成
func (t *Topology) GenerateNodes() error {
	if _, ok := t.topologyInitSteps[GenerateNodes]; ok {
		topologyLogger.Debugf("already generate nodes")
		return nil // 重复生成没有必要，但是实际上只要返回就行，不是错误
	}

	// 进行所有的节点的遍历
	for _, nodeParam := range t.TopologyStartParams.TopologyParams.Nodes {
		var abstractNode *node.AbstractNode
		nodeType, err := types.ResolveNodeType(nodeParam.Type)
		if err != nil {
			return fmt.Errorf("resolve node type failed, %s", err)
		}
		switch *nodeType {
		case types.NetworkNodeType_Router, types.NetworkNodeType_LirNode:
			if err := nodeParam.ValidateRouterOptions(); err != nil {
				return err
			}
			routerTmp := nodes.NewRouterWithOptions(nodeParam)
			t.Routers = append(t.Routers, routerTmp)
			// 注意只能唯一创建一次
			abstractNode = node.NewAbstractNode(types.NetworkNodeType_Router, routerTmp, Instance.TopologyGraph)
			t.RouterAbstractNodes = append(t.RouterAbstractNodes, abstractNode)
			t.AllAbstractNodes = append(t.AllAbstractNodes, abstractNode)
			t.AbstractNodesMap[routerTmp.ContainerName] = abstractNode
		case types.NetworkNodeType_ChainMakerNode:
			chainmakerTmp := nodes.NewChainmakerNode(nodeParam.Index, nodeParam.X, nodeParam.Y)
			t.ChainmakerNodes = append(t.ChainmakerNodes, chainmakerTmp)
			// 注意只能唯一创建一次
			abstractNode = node.NewAbstractNode(types.NetworkNodeType_ChainMakerNode, chainmakerTmp, Instance.TopologyGraph)
			t.ChainMakerAbstractNodes = append(t.ChainMakerAbstractNodes, abstractNode)
			t.AllAbstractNodes = append(t.AllAbstractNodes, abstractNode)
			t.AbstractNodesMap[chainmakerTmp.ContainerName] = abstractNode
		case types.NetworkNodeType_FabricPeerNode:
			topologyLogger.Debug("create fabric peer node")
			fabricPeerTmp := nodes.NewFabricPeerNode(nodeParam.Index, nodeParam.X, nodeParam.Y)
			t.FabricPeerNodes = append(t.FabricPeerNodes, fabricPeerTmp)
			// 注意只能进行一次抽象节点的创建
			abstractNode = node.NewAbstractNode(types.NetworkNodeType_FabricPeerNode, fabricPeerTmp, Instance.TopologyGraph)
			t.FabricPeerAbstractNodes = append(t.FabricPeerAbstractNodes, abstractNode)
			t.AllAbstractNodes = append(t.AllAbstractNodes, abstractNode)
			t.AbstractNodesMap[fabricPeerTmp.ContainerName] = abstractNode
		case types.NetworkNodeType_FabricOrderNode:
			topologyLogger.Debug("create fabric order node")
			fabricOrderTmp := nodes.NewFabricOrderNode(nodeParam.Index, nodeParam.X, nodeParam.Y)
			t.FabricOrdererNodes = append(t.FabricOrdererNodes, fabricOrderTmp)
			// 注意只能进行一次抽象节点的创建
			abstractNode = node.NewAbstractNode(types.NetworkNodeType_FabricOrderNode, fabricOrderTmp, Instance.TopologyGraph)
			t.FabricOrderAbstractNodes = append(t.FabricOrderAbstractNodes, abstractNode)
			t.AllAbstractNodes = append(t.AllAbstractNodes, abstractNode)
			t.AbstractNodesMap[fabricOrderTmp.ContainerName] = abstractNode
		case types.NetworkNodeType_MaliciousNode:
			topologyLogger.Debug("create malicious node")
			maliciousTmp := nodes.NewMaliciousNode(nodeParam.Index, nodeParam.X, nodeParam.Y)
			t.MaliciousNodes = append(t.MaliciousNodes, maliciousTmp)
			// 注意只能进行一次抽象节点的创建
			abstractNode = node.NewAbstractNode(types.NetworkNodeType_MaliciousNode, maliciousTmp, Instance.TopologyGraph)
			t.MaliciousAbstractNodes = append(t.MaliciousAbstractNodes, abstractNode)
			t.AllAbstractNodes = append(t.AllAbstractNodes, abstractNode)
			t.AbstractNodesMap[maliciousTmp.ContainerName] = abstractNode
		case types.NetworkNodeType_FiscoBcosNode:
			topologyLogger.Debug("create fisco bcos node")
			fiscoBcosNodeTmp := nodes.NewFiscoBcosNode(nodeParam.Index, nodeParam.X, nodeParam.Y)
			t.FiscoBcosNodes = append(t.FiscoBcosNodes, fiscoBcosNodeTmp)
			// 注意只能进行一次抽象节点的创建
			abstractNode = node.NewAbstractNode(types.NetworkNodeType_FiscoBcosNode, fiscoBcosNodeTmp, Instance.TopologyGraph)
			t.FiscoBcosAbstractNodes = append(t.FiscoBcosAbstractNodes, abstractNode)
			t.AllAbstractNodes = append(t.AllAbstractNodes, abstractNode)
			t.AbstractNodesMap[fiscoBcosNodeTmp.ContainerName] = abstractNode
		default:
			return fmt.Errorf("unsupported node type: %s", (*nodeType).String())
		}
		if types.IsBlockChainType(*nodeType) {
			t.AllChainAbstractNodes = append(t.AllChainAbstractNodes, abstractNode)
		}
	}

	// 判断哪些链的配置应该被激活
	t.ChainMakerEnabled = len(t.ChainmakerNodes) > 0
	t.FabricEnabled = (len(t.FabricOrdererNodes) > 0) && (len(t.FabricPeerNodes) > 0)
	t.FiscoBcosEnabled = len(t.FiscoBcosNodes) > 0

	t.topologyInitSteps[GenerateNodes] = struct{}{}
	topologyLogger.Debugf("generate nodes")

	return nil
}

func (t *Topology) GenerateSubnets() error {
	if _, ok := t.topologyInitSteps[GenerateSubnets]; ok {
		topologyLogger.Debugf("already generate subnets")
		return nil
	}
	var err error
	var ipv4Subnets []iplib.Net4
	var ipv6Subnets []iplib.Net6

	// 进行 ipv4 的子网的生成
	ipv4Subnets, err = network.GenerateIPv4Subnets(configs.TopConfiguration.StartTopologyParams.NetworkConfig.BaseV4NetworkAddress)
	if err != nil {
		return fmt.Errorf("generate subnets: %w", err)
	}
	t.Ipv4SubNets = ipv4Subnets

	// 进行 ipv6 的子网的生成
	ipv6Subnets, err = network.GenerateIpv6Subnets(configs.TopConfiguration.StartTopologyParams.NetworkConfig.BaseV6NetworkAddress)
	if err != nil {
		return fmt.Errorf("generate subnets: %w", err)
	}
	t.Ipv6SubNets = ipv6Subnets

	t.topologyInitSteps[GenerateSubnets] = struct{}{}
	topologyLogger.Debugf("generate subnets")
	return nil
}

func (t *Topology) GenerateLinks() error {
	edgeIDs := map[string]bool{}
	for _, spec := range t.TopologyStartParams.TopologyParams.Links {
		if spec.ForwardLossPPM < 0 || spec.ForwardLossPPM > 1000000 || spec.ReverseLossPPM < 0 || spec.ReverseLossPPM > 1000000 {
			return fmt.Errorf("link %s: general loss must be in 0..1000000 ppm", spec.EdgeID)
		}
		if spec.EdgeID == "" && (spec.ForwardLossPPM != 0 || spec.ReverseLossPPM != 0) {
			return fmt.Errorf("general link loss requires edge_id")
		}
		if t.TopologyStartParams.PathValidationParams.SecPathMabConfig.Enabled && spec.EdgeID == "" {
			return fmt.Errorf("SEC_PATH_MAB links require edge_id; regenerate the topology")
		}
		if spec.EdgeID == "" && (spec.ForwardFault != nil || spec.ReverseFault != nil) {
			return fmt.Errorf("edge fault requires edge_id")
		}
		if err := spec.ForwardFault.Validate(); err != nil {
			return err
		}
		if err := spec.ReverseFault.Validate(); err != nil {
			return err
		}
		if spec.EdgeID != "" {
			for _, id := range []string{spec.EdgeID, spec.EdgeID + "/reverse"} {
				if edgeIDs[id] {
					return fmt.Errorf("duplicate edge_id %s", id)
				}
				edgeIDs[id] = true
			}
		}
	}
	if _, ok := t.topologyInitSteps[GenerateLinks]; ok {
		topologyLogger.Debugf("already generate links")
		return nil
	}

	// ----------------实际逻辑--------------------
	for _, linkTmp := range t.TopologyStartParams.TopologyParams.Links {
		// 拿到从前端传递过来的 (源节点 目的节点的参数)
		sourceNodeParam := linkTmp.SourceNode
		targetNodeParam := linkTmp.TargetNode
		// 找到节点对应的类型
		sourceAbstractNode, targetAbstractNode, err := t.getSourceNodeAndTargetNode(sourceNodeParam, targetNodeParam)
		if err != nil {
			return fmt.Errorf("get source node and target node failed, %s", err)
		}
		// 进行相应的转换
		sourceNormalNode, err := sourceAbstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return fmt.Errorf("get normal node failed, %s", err)
		}
		targetNormalNode, err := targetAbstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return fmt.Errorf("get normal node failed, %s", err)
		}
		// 获取类型
		// Wire identity may be legacy LirNode even though both execute as Router.
		sourceNodeType := sourceNormalNode.Type
		targetNodeType := targetNormalNode.Type
		currentLinkNums := len(t.Links)
		linkId := currentLinkNums + 1
		var linkType types.NetworkLinkType
		var bandWidth int
		if linkTmp.LinkType == "access" {
			linkType = types.NetworkLinkType_AccessLink
			bandWidth = 20 * 1e6 // 没有限制
		} else {
			linkType = types.NetworkLinkType_BackboneLink
			bandWidth = linux_tc_api.LargeBandwidth // 没有限制
		}
		ipv4SubNet := t.Ipv4SubNets[currentLinkNums]                                                                                                                           // 获取当前ipv4 子网
		ipv6SubNet := t.Ipv6SubNets[currentLinkNums]                                                                                                                           // 获取当前 ipv6 子网
		sourceNormalNode.ConnectedIpv4SubnetList = append(sourceNormalNode.ConnectedIpv4SubnetList, ipv4SubNet.String())                                                       // 卫星添加ipv4子网
		targetNormalNode.ConnectedIpv4SubnetList = append(targetNormalNode.ConnectedIpv4SubnetList, ipv4SubNet.String())                                                       // 卫星添加ipv4子网
		sourceNormalNode.ConnectedIpv6SubnetList = append(sourceNormalNode.ConnectedIpv6SubnetList, ipv6SubNet.String())                                                       // 卫星添加ipv6子网
		targetNormalNode.ConnectedIpv6SubnetList = append(targetNormalNode.ConnectedIpv6SubnetList, ipv6SubNet.String())                                                       // 卫星添加ipv6子网
		sourceIpv4Addr, targetIpv4Addr := network.GenerateTwoAddrsFromIpv4Subnet(ipv4SubNet)                                                                                   // 提取ipv4第一个和第二个地址
		sourceIpv6Addr, targetIpv6Addr := network.GenerateTwoAddrsFromIpv6Subnet(ipv6SubNet)                                                                                   // 提取ipv6第一个和第二个地址
		sourceIfName := fmt.Sprintf("%s%d_idx%d", types.GetPrefix(sourceNodeType), sourceNormalNode.Id, sourceNormalNode.Ifidx)                                                // 源接口名
		targetIfName := fmt.Sprintf("%s%d_idx%d", types.GetPrefix(targetNodeType), targetNormalNode.Id, targetNormalNode.Ifidx)                                                // 目的接口名
		t.NetworkInterfaces += 1                                                                                                                                               // 接口数量 ++
		sourceIntf := intf.NewNetworkInterface(sourceNormalNode.Ifidx, sourceIfName, sourceIpv4Addr, sourceIpv6Addr, targetIpv4Addr, targetIpv6Addr, t.NetworkInterfaces, nil) // 创建第一个接口
		t.NetworkInterfaces += 1                                                                                                                                               // 接口数量 ++
		targetIntf := intf.NewNetworkInterface(targetNormalNode.Ifidx, targetIfName, targetIpv4Addr, targetIpv6Addr, sourceIpv4Addr, sourceIpv6Addr, t.NetworkInterfaces, nil) // 创建第二个接口
		sourceNormalNode.IfNameToInterfaceMap[sourceIfName] = sourceIntf                                                                                                       // 设置源节点地址
		targetNormalNode.IfNameToInterfaceMap[targetIfName] = targetIntf                                                                                                       // 设置目的节点地址
		sourceNormalNode.Interfaces = append(sourceNormalNode.Interfaces, sourceIntf)                                                                                          // 源接口
		targetNormalNode.Interfaces = append(targetNormalNode.Interfaces, targetIntf)                                                                                          // 目的接口
		abstractLink := link.NewAbstractLink(linkType,
			linkId,
			sourceNodeType, targetNodeType,
			sourceNormalNode.Id, targetNormalNode.Id,
			sourceNormalNode.ContainerName, targetNormalNode.ContainerName,
			sourceIntf, targetIntf,
			sourceAbstractNode, targetAbstractNode,
			bandWidth,
			Instance.TopologyGraph,
			ipv4SubNet,
			ipv6SubNet)
		sourceNormalNode.Ifidx++
		abstractLink.ForwardLossPPM, abstractLink.ReverseLossPPM = linkTmp.ForwardLossPPM, linkTmp.ReverseLossPPM
		sourceIntf.EdgeID, sourceIntf.EdgeFault = linkTmp.EdgeID, linkTmp.ForwardFault
		targetIntf.EdgeFault = linkTmp.ReverseFault
		if linkTmp.EdgeID != "" {
			targetIntf.EdgeID = linkTmp.EdgeID + "/reverse"
		}
		targetNormalNode.Ifidx++
		t.Links = append(t.Links, abstractLink)
		if _, ok := t.AllLinksMap[sourceNormalNode.ContainerName]; !ok {
			t.AllLinksMap[sourceNormalNode.ContainerName] = make(map[string]*link.AbstractLink)
		}
		key := targetNormalNode.ContainerName
		if _, exists := t.AllLinksMap[sourceNormalNode.ContainerName][key]; exists {
			// 简单图保留连通性；完整链路表保留每条平行 veth，防止接口配置遗漏。
			key = fmt.Sprintf("%s#link-%d", key, linkId)
		}
		t.AllLinksMap[sourceNormalNode.ContainerName][key] = abstractLink
	}
	// -------------------------------------------

	t.topologyInitSteps[GenerateLinks] = struct{}{}
	topologyLogger.Debugf("generate links")
	return nil
}

// getSourceNodeAndTargetNode 获取源和目的抽象节点
func (t *Topology) getSourceNodeAndTargetNode(sourceNodeParam, targetNodeParam topologyparams.NodeParam) (*node.AbstractNode, *node.AbstractNode, error) {
	sourceNode, err := t.getAbstractNodeByNodeParam(sourceNodeParam)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve source node failed: %w", err)
	}
	targetNode, err := t.getAbstractNodeByNodeParam(targetNodeParam)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve target node failed: %w", err)
	}
	return sourceNode, targetNode, nil
}

// getAbstractNodeByNodeParam 按节点类型与编号查找已生成的抽象节点。
// 不能把 Index 当作数组下标：节点编号可能是稀疏的，且数组顺序取决于输入顺序。
func (t *Topology) getAbstractNodeByNodeParam(nodeParam topologyparams.NodeParam) (*node.AbstractNode, error) {
	if _, err := types.ResolveNodeType(nodeParam.Type); err != nil {
		return nil, fmt.Errorf("resolve node type failed: %w", err)
	}
	nodeName, err := topologyparams.ResolveNodeNameWithNodeParam(&nodeParam)
	if err != nil {
		return nil, fmt.Errorf("resolve node name failed: %w", err)
	}
	abstractNode, ok := t.AbstractNodesMap[nodeName]
	if !ok {
		return nil, fmt.Errorf("node %s not found", nodeName)
	}
	return abstractNode, nil
}

// GenerateFrrConfigurationFiles 进行 frr 配置文件的生成
func (t *Topology) GenerateFrrConfigurationFiles() error {
	if _, ok := t.topologyInitSteps[GenerateFrrConfigurationFiles]; ok {
		topologyLogger.Debugf("already generate frr configuration files")
		return nil
	}

	selectedOspfVersion := configs.TopConfiguration.StartTopologyParams.NetworkConfig.OspfVersion

	for index, abstractNode := range t.AllAbstractNodes {
		routerId := index + 1
		normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return fmt.Errorf("unsupported ")
		}
		if err := normalNode.GenerateFrrConfig(routerId, selectedOspfVersion); err != nil {
			return err
		}
	}

	t.topologyInitSteps[GenerateFrrConfigurationFiles] = struct{}{}
	topologyLogger.Debugf("generate frr configuration files")
	return nil
}

// GenerateChainMakerConfig 进行 ChainMaker 配置文件的生成
func (t *Topology) GenerateChainMakerConfig() error {
	if _, ok := t.topologyInitSteps[GenerateChainMakerConfig]; ok {
		topologyLogger.Debugf("already generate chain maker config")
		return nil
	}

	chainMakerNodeCount := len(t.ChainmakerNodes)
	if chainMakerNodeCount == 0 {
		topologyLogger.Debugf("no chainmaker nodes -> not generate")
		return nil
	}

	// Configuration names, ports and org IDs use the node ID, not slice order.
	ipv4Addresses := make([]string, chainMakerNodeCount)
	for _, n := range t.ChainmakerNodes {
		if n.Id < 1 || n.Id > chainMakerNodeCount || ipv4Addresses[n.Id-1] != "" || len(n.Interfaces) == 0 {
			return fmt.Errorf("ChainMaker nodes require unique contiguous IDs 1..%d and a network interface", chainMakerNodeCount)
		}
		ipv4Addresses[n.Id-1] = strings.SplitN(n.Interfaces[0].SourceIpv4Addr, "/", 2)[0]
	}
	t.chainMakerPrepare = chainmaker_prepare.NewChainMakerPrepare(chainMakerNodeCount, ipv4Addresses, t.TopologyStartParams.BlockChainParams.BasicBlockChainParmas.ConsensusType)
	err := t.chainMakerPrepare.Generate()
	t.TopologyStartParams.ChainMakerRuntime = t.chainMakerPrepare.Runtime
	if err != nil {
		return fmt.Errorf("generate chain maker config files failed, %s", err)
	}

	t.topologyInitSteps[GenerateChainMakerConfig] = struct{}{}
	topologyLogger.Debugf("generate chain maker config")
	return nil
}

// GenerateFabricConfig 进行 fabric 配置文件的生成
func (t *Topology) GenerateFabricConfig() error {
	if _, ok := t.topologyInitSteps[GenerateFabricConfig]; ok {
		topologyLogger.Debugf("already generate fabric config")
		return nil
	}

	// 进行对等节点数量的获取
	fabricPeerNodesCount := len(t.FabricPeerNodes)
	// 进行排序节点数量的获取
	fabricOrdererNodesCount := len(t.FabricOrdererNodes)

	// 如果都为0 直接返回
	if (fabricPeerNodesCount == 0) && (fabricOrdererNodesCount == 0) {
		topologyLogger.Debugf("no fabric nodes -> not generate")
		return nil
	}

	// 创建 fabric prepare 准备对象
	fabricPrepare := fabric_prepare.NewFabricPrepare(fabricPeerNodesCount, fabricOrdererNodesCount)

	// 进行配置文件的生成
	err := fabricPrepare.Generate()
	if err != nil {
		return fmt.Errorf("generate fabric config files failed, %s", err)
	}

	t.topologyInitSteps[GenerateFabricConfig] = struct{}{}
	topologyLogger.Debugf("generate fabric config")
	return nil
}

func (t *Topology) GenerateFiscoBcosConfig() error {
	if _, ok := t.topologyInitSteps[GenerateFiscoBcosConfig]; ok {
		topologyLogger.Debugf("already generate fisco bcos config")
		return nil
	}

	// 进行总的 fisco bcos 节点数量的获取
	fiscoBcosNodesCount := len(t.FiscoBcosNodes)

	// 如果为空, 直接进行返回
	if fiscoBcosNodesCount == 0 {
		topologyLogger.Debugf("no fisco bcos nodes -> not generate")
		return nil
	}

	// 获取 fisco bcos 的 ip address
	ipAddresses := make([]string, 0)
	for _, fiscoBcosNode := range t.FiscoBcosNodes {
		ipAddresses = append(ipAddresses, fiscoBcosNode.Interfaces[0].SourceIpv4Addr)
	}

	// 获取 p2p start port
	p2pStartPort := configs.TopConfiguration.StartTopologyParams.BlockChainParams.FiscoBcosParams.P2pStartPort

	// 创建 fisco bcos prepare
	fiscoBcosPrepare := fisco_bcos_prepare.NewFiscoBcosPrepare(fiscoBcosNodesCount, ipAddresses, p2pStartPort)
	err := fiscoBcosPrepare.Generate()
	if err != nil {
		return fmt.Errorf("generate fisco bcos config files failed, %s", err)
	}

	t.topologyInitSteps[GenerateFiscoBcosConfig] = struct{}{}
	topologyLogger.Debugf("generate fisco bcos config")
	return nil
}

func (t *Topology) GenerateFabricNodeIDtoAddressMapping() error {
	if _, ok := t.topologyInitSteps[GenerateFabricNodeIDtoAddressMapping]; ok {
		topologyLogger.Debugf("already generate fabricNodeIDtoAddressMapping")
		return nil
	}

	finalString := ""
	for index, fabricOrdererNode := range t.FabricOrdererNodes {
		ordererDomainName := fmt.Sprintf("orderer%d.example.com", fabricOrdererNode.Id)
		ordererGeneralListenPort := configs.TopConfiguration.StartTopologyParams.BlockChainParams.FabricParams.OrderGeneralListenStartPort + fabricOrdererNode.Id
		if index != (len(t.FabricOrdererNodes) - 1) {
			finalString += fmt.Sprintf("%d,%s:%d\n", fabricOrdererNode.Id, ordererDomainName, ordererGeneralListenPort)
		} else {
			finalString += fmt.Sprintf("%d,%s:%d", fabricOrdererNode.Id, ordererDomainName, ordererGeneralListenPort)
		}
	}

	for _, fabricOrdererNode := range t.FabricOrdererNodes {
		var outputFilePath string
		containerName := fabricOrdererNode.ContainerName
		containerDir := filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, containerName)
		fabricDir := filepath.Join(containerDir, "fabric")

		err := fsutil.Generate(fabricDir)
		if err != nil {
			return fmt.Errorf("generate fabric dir failed")
		}
		outputFilePath = filepath.Join(fabricDir, "fabric_id_to_address.conf")
		// 创建一个文件
		// /simulation/containerName/fabric_id_to_address.conf
		f, err := os.Create(outputFilePath)
		if err != nil {
			return fmt.Errorf("error create file %v", err)
		}
		_, err = f.WriteString(finalString)
		if err != nil {
			return fmt.Errorf("error write file %w", err)
		}
	}

	t.topologyInitSteps[GenerateFabricNodeIDtoAddressMapping] = struct{}{}
	topologyLogger.Debugf("generate fabricNodeID to address mapping")
	return nil
}

// GenerateAddressMapping 生成地址映射
func (t *Topology) GenerateAddressMapping() error {
	if err := route.PopulateNodeBasics(t.AllAbstractNodes, t.AllLinksMap); err != nil {
		return err
	}
	if err := t.prepareMabLearning(); err != nil {
		return err
	}
	// 攻击节点使用独立镜像，保留其既有地址文件；LirNode 只消费 JSON。
	for _, abstract := range t.AllAbstractNodes {
		if abstract.Type != types.NetworkNodeType_MaliciousNode {
			continue
		}
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		text := ""
		for _, endpoint := range n.Config.Endpoints {
			text += fmt.Sprintf("%s->%d->%s->%s\n", endpoint.Name, endpoint.GraphNodeID, endpoint.IPv4, endpoint.IPv6)
		}
		routeDir := filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, n.ContainerName, "route")
		if err := os.MkdirAll(routeDir, 0755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(routeDir, "address_mapping.conf"), []byte(text), 0644); err != nil {
			return err
		}
	}
	t.topologyInitSteps[GenerateAddressMapping] = struct{}{}
	return nil
}

func (t *Topology) GeneratePortMapping() error {
	if _, ok := t.topologyInitSteps[GeneratePortMapping]; ok {
		topologyLogger.Debugf("already generate port mapping")
		return nil
	}

	chainMakerPortMapping, err := t.GetContainerNameToChainMakerPortMapping()
	if err != nil {
		return fmt.Errorf("generate port mapping files failed: %w", err)
	}

	fabricPortMapping, err := t.GetContainerNameToFabricPortMapping()
	if err != nil {
		return fmt.Errorf("generate fabric port mapping files failed: %w", err)
	}

	fiscoBcosPortMapping, err := t.GetContainerNameToFiscoBcosPortMapping()
	if err != nil {
		return fmt.Errorf("generate fisco bcos port mapping files failed: %w", err)
	}

	finalString := ""
	// 对容器名排序，保证每次生成的文件内容一致（map 遍历顺序是随机的）
	sortedChainMakerKeys := make([]string, 0, len(chainMakerPortMapping))
	for key := range chainMakerPortMapping {
		sortedChainMakerKeys = append(sortedChainMakerKeys, key)
	}
	sort.Strings(sortedChainMakerKeys)
	for _, key := range sortedChainMakerKeys {
		value := chainMakerPortMapping[key]
		finalString += fmt.Sprintf("%s->%d->%d\n", key, value.p2pPort, value.rpcPort)
	}
	sortedFabricKeys := make([]string, 0, len(fabricPortMapping))
	for key := range fabricPortMapping {
		sortedFabricKeys = append(sortedFabricKeys, key)
	}
	sort.Strings(sortedFabricKeys)
	for _, key := range sortedFabricKeys {
		value := fabricPortMapping[key]
		finalString += fmt.Sprintf("%s->%d->%d\n", key, value.OrdererAdminListenPort, value.OrdererGeneralListenPort)
	}
	sortedFiscoBcosKeys := make([]string, 0, len(fiscoBcosPortMapping))
	for key := range fiscoBcosPortMapping {
		sortedFiscoBcosKeys = append(sortedFiscoBcosKeys, key)
	}
	sort.Strings(sortedFiscoBcosKeys)
	for _, key := range sortedFiscoBcosKeys {
		value := fiscoBcosPortMapping[key]
		finalString += fmt.Sprintf("%s->%d->%d\n", key, value.p2pPort, value.rpcPort)
	}

	// 进行所有节点的遍历
	for _, abstractNode := range t.AllAbstractNodes {
		var f *os.File
		var normalNode *normal_node.NormalNode
		var outputDir string
		var outputFilePath string
		normalNode, err = abstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return fmt.Errorf("generate address mapping files failed, %s", err)
		}
		containerName := normalNode.ContainerName
		outputDir = filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, containerName)
		outputFilePath = filepath.Join(outputDir, "port_mapping.conf")
		// 创建一个文件
		// /simulation/containerName/address_mapping.conf
		f, err = os.Create(outputFilePath)
		if err != nil {
			return fmt.Errorf("error create file %v", err)
		}
		_, err = f.WriteString(finalString)
		if err != nil {
			return fmt.Errorf("error write file %w", err)
		}
	}

	t.topologyInitSteps[GeneratePortMapping] = struct{}{}
	topologyLogger.Debugf("generate port mapping")
	return nil
}

// CalculateAndWriteSegmentRoutes 进行段路由的计算
func (t *Topology) CalculateAndWriteSegmentRoutes() error {
	if _, ok := t.topologyInitSteps[CalculateAndWriteSegmentRoutes]; ok {
		topologyLogger.Debugf("already calculate segment routes")
		return nil
	}

	for _, abstractNode := range t.AllAbstractNodes {
		err := route.CalculateAndWriteSegmentRoute(abstractNode, &(t.AllLinksMap), Instance.TopologyGraph)
		if err != nil {
			return fmt.Errorf("calculate route failed: %w", err)
		}
	}

	t.topologyInitSteps[CalculateAndWriteSegmentRoutes] = struct{}{}
	topologyLogger.Debugf("calculate segment routes")
	return nil
}

// CalculateAndWriteLiRRoutes 进行 LiR 路由的计算
func (t *Topology) CalculateAndWriteLiRRoutes() error {
	if err := route.PopulateLiRRoutes(t.AllAbstractNodes, &t.AllLinksMap, t.TopologyGraph, configs.TopConfiguration.StartTopologyParams.PathValidationParams.BasicConfig.TransmissionType); err != nil {
		return err
	}
	t.topologyInitSteps[CalculateAndWriteLiRRoutes] = struct{}{}
	return t.validateChainMakerP2P()
}

func (t *Topology) GenerateChainMakerIDtoNameMapping() error {
	if _, ok := t.topologyInitSteps[GenerateChainMakerIDtoNameMapping]; ok {
		topologyLogger.Debugf("already generate chainmaker id to name mapping")
		return nil
	}

	// 将 mapping 写入文件之中
	// 对 peerId 排序，保证输出顺序确定，且最后一个条目不带换行
	peerIds := make([]string, 0, len(t.chainMakerPrepare.PeerIdToIndexMapping))
	for peerId := range t.chainMakerPrepare.PeerIdToIndexMapping {
		peerIds = append(peerIds, peerId)
	}
	sort.Strings(peerIds)
	namesByID := make(map[int]string, len(t.ChainmakerNodes))
	for _, n := range t.ChainmakerNodes {
		namesByID[n.Id] = n.ContainerName
	}
	finalString := ""
	for idx, peerId := range peerIds {
		index := t.chainMakerPrepare.PeerIdToIndexMapping[peerId]
		if idx != (len(peerIds) - 1) {
			finalString += fmt.Sprintf("%s,%s\n", peerId, namesByID[index+1])
		} else {
			finalString += fmt.Sprintf("%s,%s", peerId, namesByID[index+1])
		}
	}
	// 需要进行所有的长安链节点的遍历
	for _, chainMakerNode := range t.ChainmakerNodes {
		mappingFilePath := fmt.Sprintf("%s/%s/peerIdToContainerName.txt",
			configs.TopConfiguration.PathConfig.ConfigGeneratePath,
			chainMakerNode.ContainerName)
		err := fsutil.WriteStringIntoFile(mappingFilePath, finalString)
		topologyLogger.Debug(mappingFilePath)
		if err != nil {
			return fmt.Errorf("write string into file error: %v", err)
		}
	}

	t.topologyInitSteps[GenerateChainMakerIDtoNameMapping] = struct{}{}
	topologyLogger.Debugf("generate chainmaker id to name mapping")
	return nil
}
