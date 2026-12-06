package link

import (
	"fmt"
	"runtime"

	"github.com/c-robinson/iplib/v2"
	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
	"gonum.org/v1/gonum/graph/simple"

	"zhanghefan123/security_topology/api/etcd_api"
	"zhanghefan123/security_topology/api/linux_tc_api"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/intf"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/services/update/protobuf/link"
	"zhanghefan123/security_topology/utils/protobuf"
)

type AbstractLink struct {
	ForwardLossPPM           int                    `json:"forward_loss_ppm"` // 启动时应用的通用丢包率；运行值从 netem 回读
	ReverseLossPPM           int                    `json:"reverse_loss_ppm"`
	Type                     types.NetworkLinkType  `json:"-"`                    // 链路的类型
	Id                       int                    `json:"id"`                   // 链路 id
	SourceNodeType           types.NetworkNodeType  `json:"-"`                    // 源节点类型
	TargetNodeType           types.NetworkNodeType  `json:"-"`                    // 目的节点类型
	SourceNodeId             int                    `json:"source-node_id"`       // 源节点 id
	TargetNodeId             int                    `json:"target-node_id"`       // 目的节点 id
	SourceContainerName      string                 `json:"source-node-name"`     // 源容器的名称
	TargetContainerName      string                 `json:"target-node-name"`     // 目的容器的名称
	SourceInterface          *intf.NetworkInterface `json:"source-interface"`     // 源接口
	TargetInterface          *intf.NetworkInterface `json:"target-interface"`     // 目的接口
	SourceNode               *node.AbstractNode     `json:"-"`                    // 源节点
	TargetNode               *node.AbstractNode     `json:"-"`                    // 目的节点
	BandWidth                int                    `json:"-"`                    // 带宽
	Status                   bool                   `json:"-"`                    // 状态
	NetworkSegmentIPv4       iplib.Net4             `json:"-"`                    // 网络段
	NetworkSegmentIPv6       iplib.Net6             `json:"-"`                    // 网络段
	NetworkSegmentIpv4String string                 `json:"network-segment-ipv4"` // 网络段的字符串表示
	NetworkSegmentIpv6String string                 `json:"network-segment-ipv6"` // 网络段的字符串表示
}

func NewAbstractLink(typ types.NetworkLinkType, id int,
	sourceNodeType, targetNodeType types.NetworkNodeType,
	sourceNodeId, targetNodeId int,
	sourceContainerName, targetContainerName string,
	sourceIntf, targetIntf *intf.NetworkInterface,
	sourceNode, targetNode *node.AbstractNode,
	bandWidth int,
	graphTmp *simple.DirectedGraph,
	NetworkSegmentIPv4 iplib.Net4, NetworkSegmentIPv6 iplib.Net6,
) *AbstractLink {

	// 进行星座拓扑的边的添加 (注意这是有向图, 需要进行双向的链路的添加)
	// 在这里进行了双向的链路的添加 -> 为的是方便 LiR
	// ---------------------------------------------------------
	if types.NetworkLinkType_GroundSatelliteLink != typ {
		orderEdge := graphTmp.NewEdge(sourceNode, targetNode)
		graphTmp.SetEdge(orderEdge)
		reverseOrderEdge := graphTmp.NewEdge(targetNode, sourceNode)
		graphTmp.SetEdge(reverseOrderEdge)
	}
	// ---------------------------------------------------------

	return &AbstractLink{
		Type:                     typ,
		Id:                       id,
		SourceNodeType:           sourceNodeType,
		TargetNodeType:           targetNodeType,
		SourceNodeId:             sourceNodeId,
		TargetNodeId:             targetNodeId,
		SourceContainerName:      sourceContainerName,
		TargetContainerName:      targetContainerName,
		SourceInterface:          sourceIntf,
		TargetInterface:          targetIntf,
		SourceNode:               sourceNode,
		TargetNode:               targetNode,
		BandWidth:                bandWidth,
		NetworkSegmentIPv4:       NetworkSegmentIPv4,
		NetworkSegmentIPv6:       NetworkSegmentIPv6,
		NetworkSegmentIpv4String: NetworkSegmentIPv4.String(),
		NetworkSegmentIpv6String: NetworkSegmentIPv6.String(),
	}
}

// GenerateVethPair 生成 veth pair
func (absLink *AbstractLink) GenerateVethPair() error {
	vethPair := &netlink.Veth{
		LinkAttrs: netlink.LinkAttrs{
			Name: absLink.SourceInterface.IfName,
		},
		PeerName: absLink.TargetInterface.IfName,
	}
	err := netlink.LinkAdd(vethPair)
	if err != nil {
		return fmt.Errorf("failed to create veth pair: %v", err)
	} else {
		return nil
	}
}

// RemoveVethPair 进行 veth pair 的删除
func (absLink *AbstractLink) RemoveVethPair() (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// 1. 获取环境的 namespace, 最终需要回到原始的环境
	hostNetNs, err := netns.Get()
	if err != nil {
		return fmt.Errorf("netns.Get() failed: %w", err)
	}
	defer hostNetNs.Close()
	defer func(ns netns.NsHandle) {
		nsSetErr := netns.Set(ns)
		if err == nil {
			err = nsSetErr
		}
	}(hostNetNs)

	// 获取 normalNodes
	sourceNormalNode, err := absLink.SourceNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("RemoveVethPair: failed to get normal node: %w", err)
	}
	// 获取源目 pid
	sourcePid := sourceNormalNode.Pid

	sourceNetNs, err := netns.GetFromPid(sourcePid)
	defer func(netNs *netns.NsHandle) {
		nsCloseErr := netNs.Close()
		if err == nil {
			err = nsCloseErr
		}
	}(&sourceNetNs)
	if err != nil {
		return fmt.Errorf("netns.Get() failed: %w", err)
	}

	// 6. 切换到源命名空间进行 veth 的删除 -> 其实相当于删除了对侧的veth
	if err = netns.Set(sourceNetNs); err != nil {
		return fmt.Errorf("netns.Set(sourceNetNs) failed: %v", err)
	}
	veth, err := netlink.LinkByName(absLink.SourceInterface.IfName)
	if err != nil {
		return fmt.Errorf("find veth to delete: %w", err)
	}
	err = netlink.LinkDel(veth)
	if err != nil {
		return fmt.Errorf("failed to delete veth pair: %w", err)
	}

	return nil
}

// SetVethNamespaceAndAddr 进行 veth 命名空间以及地址的设置
func (absLink *AbstractLink) SetVethNamespaceAndAddr() (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// 1. 获取环境的 namespace, 最终需要回到原始的环境
	hostNetNs, err := netns.Get()
	if err != nil {
		return fmt.Errorf("netns.Get() failed: %w", err)
	}
	defer hostNetNs.Close()
	defer func(ns netns.NsHandle) {
		nsSetErr := netns.Set(ns)
		if err == nil {
			err = nsSetErr
		}
	}(hostNetNs)

	// 2. 获取源和目的的普通节点
	sourceNormalNode, err := absLink.SourceNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("get source normal node failed: %v", err)
	}
	targetNormalNode, err := absLink.TargetNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("get target normal node failed: %v", err)
	}

	// 3. 获取源目 pid
	sourcePid := sourceNormalNode.Pid
	targetPid := targetNormalNode.Pid

	// 4. 获取源目 netns
	// ---------------------------------------------------------------------
	sourceNetNs, err := netns.GetFromPid(sourcePid)
	defer func(netNs *netns.NsHandle) {
		nsCloseErr := netNs.Close()
		if err == nil {
			err = nsCloseErr
		}
	}(&sourceNetNs)
	if err != nil {
		return fmt.Errorf("netns.Get() failed: %w", err)
	}

	targetNetNs, err := netns.GetFromPid(targetPid)
	defer func(netNs *netns.NsHandle) {
		nsCloseErr := netNs.Close()
		if err == nil {
			err = nsCloseErr
		}
	}(&targetNetNs)
	if err != nil {
		return fmt.Errorf("netns.Get() failed: %w", err)
	}
	// ---------------------------------------------------------------------

	// 5. 将源接口设置到命名空间之中
	// ---------------------------------------------------------------------
	// 5.1 find veth by name
	sourceVeth, err := netlink.LinkByName(absLink.SourceInterface.IfName)
	if err != nil {
		return fmt.Errorf("get link by name failed: %v", err)
	}
	// 5.2 set veth into namespace
	if err = netlink.LinkSetNsFd(sourceVeth, int(sourceNetNs)); err != nil {
		return fmt.Errorf("netlink.LinkSetNsFd(sourceVeth, int(sourceNetNs)) failed: %v", err)
	}
	// 5.3 set into interface
	absLink.SourceInterface.Veth = &sourceVeth
	// ---------------------------------------------------------------------

	// 6. 将目的接口设置到命名空间
	// ---------------------------------------------------------------------
	// 6.1 find veth by name
	targetVeth, err := netlink.LinkByName(absLink.TargetInterface.IfName)
	if err != nil {
		return fmt.Errorf("get link by name failed: %v", err)
	}
	// 6.2 set veth into namespace
	if err = netlink.LinkSetNsFd(targetVeth, int(targetNetNs)); err != nil {
		return fmt.Errorf("netlink.LinkSetNsFd(targetVeth, int(targetNetNs)) failed: %v", err)
	}
	// 6.3 set into interface
	absLink.TargetInterface.Veth = &targetVeth
	// ---------------------------------------------------------------------

	// 7. 切换到源节点的网络命名空间 (启动接口, 设置 ipv4 地址, 设置 ipv6 地址)
	// ---------------------------------------------------------------------
	if err = netns.Set(sourceNetNs); err != nil {
		return fmt.Errorf("netns.Set(sourceNetNs) failed: %v", err)
	}
	err = netlink.LinkSetUp(sourceVeth)
	if err != nil {
		return fmt.Errorf("netlink.LinkSetUp(sourceVeth) failed: %v", err)
	}
	ifName := sourceVeth.Attrs().Name

	// 8. 设置 ipv4 地址
	ipv4Addr := sourceNormalNode.IfNameToInterfaceMap[ifName].SourceIpv4Addr
	ipv4, parseErr := netlink.ParseAddr(ipv4Addr)
	if parseErr != nil {
		return fmt.Errorf("netlink.ParseAddr(%s) failed: %w", ipv4Addr, parseErr)
	}
	if err = netlink.AddrAdd(sourceVeth, ipv4); err != nil {
		return fmt.Errorf("netlink.AddrAdd(ipv4) failed: %v", err)
	}

	// 9. 设置 ipv6 地址
	ipv6Addr := sourceNormalNode.IfNameToInterfaceMap[ifName].SourceIpv6Addr
	ipv6, parseErr := netlink.ParseAddr(ipv6Addr)
	if parseErr != nil {
		return fmt.Errorf("netlink.ParseAddr(%s) failed: %w", ipv6Addr, parseErr)
	}
	if err = netlink.AddrAdd(sourceVeth, ipv6); err != nil {
		logger.GetLogger("LINK").Errorf("netlink.AddrAdd(%s) failed: %v", ipv6, err)
		return fmt.Errorf("netlink.AddrAdd(%s) failed: %w", ipv6, err)
	}
	// ---------------------------------------------------------------------

	// 10. 切换到目的节点的网络命名空间 (启动接口, 设置 ipv4 地址, 设置 ipv6 地址)
	// ---------------------------------------------------------------------
	if err = netns.Set(targetNetNs); err != nil {
		return fmt.Errorf("netns.Set(targetNetNs) failed: %v", err)
	}
	err = netlink.LinkSetUp(targetVeth)
	if err != nil {
		return fmt.Errorf("netlink.LinkSetUp(targetVeth) failed: %v", err)
	}
	ifName = targetVeth.Attrs().Name

	ipv4Addr = targetNormalNode.IfNameToInterfaceMap[ifName].SourceIpv4Addr
	ipv4, parseErr = netlink.ParseAddr(ipv4Addr)
	if parseErr != nil {
		return fmt.Errorf("netlink.ParseAddr(%s) failed: %w", ipv4Addr, parseErr)
	}
	if err = netlink.AddrAdd(targetVeth, ipv4); err != nil {
		return fmt.Errorf("netlink.AddrAdd(ipv4) failed: %v", err)
	}

	ipv6Addr = targetNormalNode.IfNameToInterfaceMap[ifName].SourceIpv6Addr
	ipv6, parseErr = netlink.ParseAddr(ipv6Addr)
	if parseErr != nil {
		return fmt.Errorf("netlink.ParseAddr(%s) failed: %w", ipv6Addr, parseErr)
	}
	if err = netlink.AddrAdd(targetVeth, ipv6); err != nil {
		logger.GetLogger("LINK").Errorf("netlink.AddrAdd(%s) failed: %v", ipv6, err)
		return fmt.Errorf("netlink.AddrAdd(%s) failed: %w", ipv6, err)
	}
	// ---------------------------------------------------------------------

	return nil
}

// EtcdEntry 编码星间链路初始信息，由调用方统一批量提交。
func (absLink *AbstractLink) EtcdEntry() etcd_api.Entry {
	linkPb := &link.Link{
		Type:            link.LinkType_LINK_TYPE_INTER_SATELLITE_LINK,
		Id:              int32(absLink.Id),
		SourceNodeId:    int32(absLink.SourceNodeId),
		TargetNodeId:    int32(absLink.TargetNodeId),
		SourceIfaceName: absLink.SourceInterface.IfName,
		TargetIfaceName: absLink.TargetInterface.IfName,
		Bandwidth:       0,
		Delay:           0,
	}
	linkInBytes := protobuf.MustMarshal(linkPb)
	linkPrefix := configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig.EtcdPrefix.ISLsPrefix
	linkKey := fmt.Sprintf("%s/%d", linkPrefix, absLink.Id)
	return etcd_api.Entry{Key: linkKey, Value: string(linkInBytes)}
}

// SetLinkParams 设置链路属性
func (absLink *AbstractLink) SetLinkParams() error {
	var sourceNode, targetNode *normal_node.NormalNode
	sourceNode, err := absLink.SourceNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("failed to get source normal node: %w", err)
	}
	targetNode, err = absLink.TargetNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("failed to get target normal node: %w", err)
	}
	if absLink.BandWidth != linux_tc_api.LargeBandwidth {
		// 只有 access link 才需要进行带宽的设置
		if absLink.Type == types.NetworkLinkType_AccessLink {
			err = linux_tc_api.SetInterfaceBandwidth(absLink.SourceInterface, sourceNode.Pid, absLink.BandWidth)
			if err != nil {
				return fmt.Errorf("failed to set link params: %w", err)
			}
			err = linux_tc_api.SetInterfaceBandwidth(absLink.TargetInterface, targetNode.Pid, absLink.BandWidth)
			if err != nil {
				return fmt.Errorf("failed to set link params: %w", err)
			}
		}
		logger.GetLogger("LINK").Debug("set link params")
	} else {
		delayInMs := configs.TopConfiguration.StartTopologyParams.TopologyParams.PerLinkDelay
		if delayInMs != 0.0 {
			err = linux_tc_api.SetInterfaceDelay(absLink.SourceInterface, sourceNode.Pid, delayInMs)
			if err != nil {
				return fmt.Errorf("failed to set backbone link params: %v", err)
			}
			err = linux_tc_api.SetInterfaceDelay(absLink.TargetInterface, targetNode.Pid, delayInMs)
			if err != nil {
				return fmt.Errorf("failed to set backbone link params: %v", err)
			}
		} else {
			logger.GetLogger("LINK").Debugf("not set delay since delay equals zero\n")
		}
	}

	// 时延和带宽完成后再应用丢包率，避免初始化根队列覆盖丢包配置。
	if absLink.ForwardLossPPM != 0 {
		if _, err := linux_tc_api.InterfaceLoss(sourceNode.Pid, absLink.SourceInterface.IfName, &absLink.ForwardLossPPM); err != nil {
			return fmt.Errorf("set forward link loss: %w", err)
		}
	}
	if absLink.ReverseLossPPM != 0 {
		if _, err := linux_tc_api.InterfaceLoss(targetNode.Pid, absLink.TargetInterface.IfName, &absLink.ReverseLossPPM); err != nil {
			return fmt.Errorf("set reverse link loss: %w", err)
		}
	}

	//fmt.Println("set bandwidth")
	//if absLink.Type == types.NetworkLinkType_BackboneLink {
	//	var bandwidth = int(8 * 1e9)
	//	err = linux_tc_api.SetInterfaceBandwidth(absLink.SourceInterface, sourceNode.Pid, bandwidth)
	//	if err != nil {
	//		return fmt.Errorf("failed to set link params: %w", err)
	//	}
	//	err = linux_tc_api.SetInterfaceBandwidth(absLink.TargetInterface, targetNode.Pid, bandwidth)
	//	if err != nil {
	//		return fmt.Errorf("failed to set link params: %w", err)
	//	}
	//}
	//fmt.Printf("set delay\n")

	//else {
	//	if absLink.Type == types.NetworkLinkType_BackboneLink {
	//		fmt.Printf("set delay\n")
	//		delayInMs := 20
	//		err = linux_tc_api.SetInterfaceDelay(absLink.SourceInterface, sourceNode.Pid, delayInMs)
	//		if err != nil {
	//			return fmt.Errorf("failed to set backbone link params: %v", err)
	//		}
	//		err = linux_tc_api.SetInterfaceDelay(absLink.TargetInterface, targetNode.Pid, delayInMs)
	//		if err != nil {
	//			return fmt.Errorf("failed to set backbone link params: %v", err)
	//		}
	//	}
	//}
	return nil
}
