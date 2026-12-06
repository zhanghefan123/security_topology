package startup

import (
	"fmt"
	"math"

	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/services/http_server/params/network"
)

// resolveTopologyProtocols translates legacy input once. Runtime consumers use
// the resolved topology selection; old per-node switches cannot override it.
func resolveTopologyProtocols(p *StartTopologyParams) error {
	basic := &p.PathValidationParams.BasicConfig
	// 统一迁移 YAML/旧实验参数，星座没有绘图节点也必须执行。
	if basic.RoutingTableType == 0 || basic.RoutingTableType == 1 {
		basic.RoutingTableType = 2
	}
	if basic.RoutingTableType != 2 && basic.RoutingTableType != 3 {
		return fmt.Errorf("路由表类型必须为 2（哈希表）或 3（多路径表）")
	}
	if len(p.TopologyParams.Nodes) == 0 {
		return nil
	} // Constellation has its own configuration.
	n := &p.NetworkConfig
	mab := &p.PathValidationParams.SecPathMabConfig
	selection := n.Protocols
	if selection == nil {
		selection = p.TopologyParams.Protocols
	}
	explicit := selection != nil
	if selection == nil {
		selection = &network.Protocols{
			OSPFv2: n.EnableFrr && (n.OspfVersion == "ospfv2" || n.OspfVersion == "dual"),
			OSPFv3: n.EnableFrr && (n.OspfVersion == "ospfv3" || n.OspfVersion == "dual"), SRv6: n.EnableSRv6,
			LiR: basic.RoutingTableType != 3, RoutingTableType: basic.RoutingTableType,
		}
		for _, node := range p.TopologyParams.Nodes {
			if node.IsRouter() && node.PathValidationEnabled() {
				selection.PathValidation = true
				if node.SecPathMabEnabled(mab.Enabled) {
					selection.SecPathMab = mab.SecPathMabType
				}
			}
		}
		if !selection.PathValidation {
			selection.LiR, selection.RoutingTableType = true, 2
		}
	}
	resolved := *selection
	// 页面只选择网络能力；手动 MAB 的策略和候选图由传输任务提供。
	// 无显式协议选择的旧实验入口仍保留启动时初始化的行为。
	if explicit && !resolved.UsesChainMakerMAB() {
		resolved.SecPathMab = 0
	}
	if resolved.ChainMakerP2P == "" {
		resolved.ChainMakerP2P = "IP"
	}
	if resolved.ChainMakerP2P != "IP" && !resolved.UsesNativeChainMakerP2P() {
		return fmt.Errorf("不支持的 ChainMaker P2P 承载协议: %s", resolved.ChainMakerP2P)
	}
	if resolved.UsesNativeChainMakerP2P() {
		if resolved.RoutingTableType == 3 || (!resolved.UsesChainMakerMAB() && resolved.SecPathMab != 0) {
			return fmt.Errorf("ChainMaker 固定协议承载需要单播路由表；只有选择 SEC_PATH_MAB 承载时才允许开启学习")
		}
		if resolved.ChainMakerP2P == "LIR" && !resolved.LiR {
			return fmt.Errorf("ChainMaker LiR 承载需要启用 LiR")
		}
		if resolved.ChainMakerP2P != "LIR" && !resolved.PathValidation {
			return fmt.Errorf("ChainMaker %s 承载需要启用路径验证", resolved.ChainMakerP2P)
		}
		if resolved.ChainMakerP2P == "SELIR" && basic.SelirType != 1 && basic.SelirType != 2 {
			return fmt.Errorf("ChainMaker SELiR 承载需要 selir_variant 为 1 或 2")
		}
		if resolved.ChainMakerP2P == "EPIC" && basic.EpicType != 1 && basic.EpicType != 2 {
			return fmt.Errorf("ChainMaker EPIC 承载需要 epic_variant 为 1 或 2")
		}
		peers := 0
		for _, node := range p.TopologyParams.Nodes {
			if node.Type == "ChainMakerNode" {
				peers++
			} else if !node.IsRouter() {
				return fmt.Errorf("ChainMaker 协议承载拓扑仅支持 ChainMaker 和 Router 节点，节点 %s 不支持统一网络运行时", node.Type)
			}
		}
		if peers < 2 {
			return fmt.Errorf("ChainMaker 协议承载至少需要两个 ChainMaker 节点")
		}
		base := p.BlockChainParams.ChainMakerParams.P2pStartPort
		if base < 1 || base > 65535-peers+1 {
			return fmt.Errorf("ChainMaker P2P 端口范围无效")
		}
		if resolved.UsesChainMakerMAB() {
			if resolved.SecPathMab != 1 {
				return fmt.Errorf("ChainMaker SEC_PATH_MAB 仅允许 fixed_batch（策略 1），不允许 dynamic_batch 或路径级 MAB")
			}
			if peers > 65 {
				return fmt.Errorf("native 运行时每个节点最多支持 64 个对端")
			}
			if resolved.ChainMakerMAB == nil {
				resolved.ChainMakerMAB = &network.ChainMakerMAB{}
			}
			m := *resolved.ChainMakerMAB
			if m.BatchSize == 0 {
				m.BatchSize = 30
			}
			if m.LearningRate == 0 {
				m.LearningRate = .01
			}
			if m.MinimumDeliveryRatio == 0 {
				m.MinimumDeliveryRatio = .9
			}
			if m.BatchSize < 1 || m.BatchSize > 60000 ||
				math.IsNaN(m.LearningRate) || math.IsInf(m.LearningRate, 0) || m.LearningRate <= 0 || m.LearningRate > 1 ||
				math.IsNaN(m.MinimumDeliveryRatio) || math.IsInf(m.MinimumDeliveryRatio, 0) || m.MinimumDeliveryRatio <= 0 || m.MinimumDeliveryRatio >= 1 {
				return fmt.Errorf("ChainMaker MAB 学习参数无效")
			}
			c := network.DefaultMABProbe()
			if m.Probe != nil {
				if m.Probe.PeerPPS != 0 {
					c.PeerPPS = m.Probe.PeerPPS
				}
				if m.Probe.NodePPS != 0 {
					c.NodePPS = m.Probe.NodePPS
				}
				if m.Probe.PayloadBytes != 0 {
					c.PayloadBytes = m.Probe.PayloadBytes
				}
			}
			if c.PeerPPS < 1 || c.PeerPPS > 10000 || c.NodePPS < 1 || c.NodePPS > 10000 ||
				c.PayloadBytes < 16 || c.PayloadBytes > 548 {
				return fmt.Errorf("ChainMaker UDP 探测参数无效：速率 1..10000 包/秒，载荷 16..548 字节")
			}
			m.Probe = &c
			resolved.ChainMakerMAB = &m
		}
	}
	if resolved.RoutingTableType == 0 || resolved.RoutingTableType == 1 {
		resolved.RoutingTableType = 2
	}
	if resolved.RoutingTableType != 2 && resolved.RoutingTableType != 3 {
		return fmt.Errorf("路由表类型必须为 2（哈希表）或 3（多路径表）")
	}
	if resolved.LiR && resolved.RoutingTableType == 3 {
		return fmt.Errorf("LiR 需要哈希路由表（类型 2），不能与类型 3 多路径实验共用")
	}
	if resolved.RoutingTableType == 3 && !resolved.PathValidation {
		return fmt.Errorf("多路径实验表需要启用路径验证")
	}
	if resolved.RoutingTableType == 3 {
		// 旧 CLI 未传该选项时沿用后端配置；页面显式选择可覆盖算法。
		if resolved.MultipathOnDemand {
			resolved.MultipathRoutingType = int(types.MultipathRoutingType_MultipathSelir)
		}
		if resolved.MultipathRoutingType == 0 {
			resolved.MultipathRoutingType = p.PathValidationParams.MultipathConfig.MultipathRoutingType
		}
		if resolved.MultipathRoutingType != int(types.MultipathRoutingType_Atlas) &&
			resolved.MultipathRoutingType != int(types.MultipathRoutingType_MultipathSelir) {
			return fmt.Errorf("请选择 Atlas 或 MULTIPATH_SELIR 多路径协议")
		}
		p.PathValidationParams.MultipathConfig.MultipathRoutingType = resolved.MultipathRoutingType
	}
	if resolved.SecPathMab < 0 || resolved.SecPathMab > 3 {
		return fmt.Errorf("不支持的 SEC_PATH_MAB 策略")
	}
	if resolved.SecPathMab != 0 && (!resolved.PathValidation || resolved.RoutingTableType == 3) {
		return fmt.Errorf("SEC_PATH_MAB 需要启用路径验证并使用哈希路由表（类型 2）")
	}
	n.Protocols = &resolved
	p.TopologyParams.Protocols = &resolved // Saved graph carries the effective startup selection.
	n.EnableFrr, n.EnableSRv6 = resolved.OSPFv2 || resolved.OSPFv3, resolved.SRv6
	switch {
	case resolved.OSPFv2 && resolved.OSPFv3:
		n.OspfVersion = "dual"
	case resolved.OSPFv3:
		n.OspfVersion = "ospfv3"
	default:
		n.OspfVersion = "ospfv2"
	}
	basic.RoutingTableType = resolved.RoutingTableType
	if explicit || (resolved.LiR && !resolved.PathValidation) {
		// A Web selection must not accidentally inherit a different experiment's
		// route-generation branch from the server YAML.
		basic.TransmissionType = -1
		if resolved.RoutingTableType == 3 {
			basic.TransmissionType = int(types.TransmissionType_MULTIPATH)
		}
	}
	mab.Enabled = resolved.SecPathMab != 0
	if mab.Enabled {
		mab.SecPathMabType = resolved.SecPathMab
	}
	// These fields remain only as adapters for legacy graph/MAB consumers.
	for i := range p.TopologyParams.Nodes {
		node := &p.TopologyParams.Nodes[i]
		if node.IsRouter() {
			pv, learning := resolved.PathValidation, mab.Enabled
			node.EnablePathValidation, node.EnableSecPathMab = &pv, &learning
		}
	}
	return nil
}
