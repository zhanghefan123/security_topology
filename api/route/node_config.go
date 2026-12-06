package route

import (
	"encoding/json"
	"fmt"
	"gonum.org/v1/gonum/graph/simple"
	"net"
	"sort"
	"strconv"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/intf"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// PopulateNodeBasics 直接从拓扑对象建立配置，不经过文本文件。
func PopulateNodeBasics(all []*node.AbstractNode, links map[string]map[string]*link.AbstractLink) error {
	endpoints := []nodeconfig.Endpoint{}
	controlPorts := map[int]string{}
	graphIDs := map[*normal_node.NormalNode]int{}
	controlOffsets := map[*normal_node.NormalNode]int{}
	usedOffsets := map[int]bool{}
	nextOffset := 1
	for _, abstract := range all {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		graphIDs[n] = int(abstract.ID() + 1)
		if graphIDs[n] >= nextOffset {
			nextOffset = graphIDs[n] + 1
		}
		// Existing LiR callers address the control service using base + local ID.
		if n.Type == types.NetworkNodeType_LirNode {
			if usedOffsets[n.Id] {
				return fmt.Errorf("duplicate LiR traffic control offset %d", n.Id)
			}
			usedOffsets[n.Id], controlOffsets[n] = true, n.Id
		}
	}
	peers := map[*intf.NetworkInterface]*normal_node.NormalNode{}
	for _, targets := range links {
		for _, edge := range targets {
			source, err := edge.SourceNode.GetNormalNodeFromAbstractNode()
			if err != nil {
				return err
			}
			target, err := edge.TargetNode.GetNormalNodeFromAbstractNode()
			if err != nil {
				return err
			}
			peers[edge.SourceInterface], peers[edge.TargetInterface] = target, source
		}
	}
	allInterfaces := []nodeconfig.Interface{}
	for _, abstract := range all {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		if n.Config == nil {
			n.Config = nodeconfig.New()
		}
		if len(n.Interfaces) == 0 {
			return fmt.Errorf("node %s has no endpoint interface", n.ContainerName)
		}
		ipv4, _, err := net.ParseCIDR(n.Interfaces[0].SourceIpv4Addr)
		if err != nil {
			return err
		}
		ipv6, _, err := net.ParseCIDR(n.Interfaces[0].SourceIpv6Addr)
		if err != nil {
			return err
		}
		n.Config.Node = nodeParameters(abstract, n)
		if n.Config.Node["lir_dynamic"] == "true" {
			ipv4 = net.ParseIP(n.Config.Node["ipv4_service_address"])
		}
		if usesUnifiedRuntime(n.Type) {
			offset := controlOffsets[n]
			if offset == 0 {
				offset = graphIDs[n]
				if usedOffsets[offset] {
					for usedOffsets[nextOffset] {
						nextOffset++
					}
					offset = nextOffset
					nextOffset++
				}
				usedOffsets[offset], controlOffsets[n] = true, offset
			}
			if err := nodeconfig.ConfigureTrafficService(n.Config, configs.TopConfiguration.StartTopologyParams.NetworkConfig.ValidationListenPort, offset); err != nil {
				return err
			}
		}
		controlPort, err := nodeconfig.TrafficControlPort(n.Config)
		if err != nil {
			return err
		}
		if controlPort != 0 {
			if previous := controlPorts[controlPort]; previous != "" {
				return fmt.Errorf("traffic control port %d collides between %s and %s", controlPort, previous, n.ContainerName)
			}
			controlPorts[controlPort] = n.ContainerName
		}
		endpoint := nodeconfig.Endpoint{Name: n.ContainerName, GraphNodeID: int(abstract.ID() + 1), IPv4: ipv4.String(), IPv6: ipv6.String(), IPv6Service: nodeconfig.PlainIPv6Service(int(n.Type), n.Id), ControlPort: controlPort}
		if n.Type == types.NetworkNodeType_ChainMakerNode {
			endpoint.ChainMakerP2PPort = configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.P2pStartPort + n.Id - 1
		}
		endpoints = append(endpoints, endpoint)
		n.Config.Interfaces = []nodeconfig.Interface{}
		for _, iface := range n.Interfaces {
			if n.Config.Node["lir_dynamic"] == "true" {
				continue
			}
			peer := peers[iface]
			if peer == nil {
				continue
			} // 不在该路径验证图内的接入链路不下发到接口表。
			address, _, err := net.ParseCIDR(iface.TargetIpv4Addr)
			if err != nil {
				return err
			}
			row := nodeconfig.Interface{Name: iface.IfName, LinkID: iface.LinkIdentifier, SourceNodeID: graphIDs[n], TargetNodeID: graphIDs[peer], PeerIPv4: address.String()}
			row.EdgeID, row.EdgeFault = iface.EdgeID, iface.EdgeFault
			n.Config.Interfaces = append(n.Config.Interfaces, row)
			allInterfaces = append(allInterfaces, row)
		}
	}
	sort.Slice(endpoints, func(i, j int) bool { return endpoints[i].Name < endpoints[j].Name })
	for _, abstract := range all {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		n.Config.Endpoints = endpoints
		n.Config.Learning.Interfaces = []nodeconfig.Interface{}
		if n.Config.Node["mab_on_demand"] == "true" || n.Id == 1 && n.Config.Node["enable_sec_path_mab"] == "true" {
			n.Config.Learning.Interfaces = allInterfaces
		}
	}
	return nil
}

func nodeParameters(abstract *node.AbstractNode, n *normal_node.NormalNode) map[string]string {
	params := configs.TopConfiguration.StartTopologyParams
	basic, mab := params.PathValidationParams.BasicConfig, params.PathValidationParams.SecPathMabConfig
	result := map[string]string{
		"node_role":              unifiedNodeRole(n.Type),
		"enable_path_validation": strconv.FormatBool(params.ConstellationConfig.LiREnabled && (types.IsSatellite(n.Type) || n.Type == types.NetworkNodeType_GroundStation)),
		"container_name":         n.ContainerName, "node_id": strconv.Itoa(n.Id), "graph_node_id": strconv.FormatInt(abstract.ID()+1, 10),
		"listen_port":               strconv.Itoa(params.NetworkConfig.ValidationListenPort + n.Id),
		"business_interface_prefix": fmt.Sprintf("%s%d_idx", types.GetPrefix(n.Type), n.Id),
		"ospf_version":              params.NetworkConfig.OspfVersion,
		"ipv6_service_address":      nodeconfig.PlainIPv6Service(int(n.Type), n.Id),
		"enable_frr":                strconv.FormatBool(params.NetworkConfig.EnableFrr), "enable_srv6": strconv.FormatBool(params.NetworkConfig.EnableSRv6),
		"bf_effective_bits": strconv.Itoa(basic.BfEffectiveBits), "pvf_effective_bits": strconv.Itoa(basic.PVFEffectiveBits),
		"hash_seed": strconv.Itoa(basic.HashSeed), "number_of_hash_functions": strconv.Itoa(basic.NumberOfHashFunctions),
		"routing_table_type": strconv.Itoa(basic.RoutingTableType), "lir_single_time_encoding_count": strconv.Itoa(basic.LiRSingleTimeEncodingCount),
		"selir_type": strconv.Itoa(basic.SelirType), "epic_type": strconv.Itoa(basic.EpicType),
		"multipath_routing_type": strconv.Itoa(params.PathValidationParams.MultipathConfig.MultipathRoutingType),
		"enable_sec_path_mab":    "false", "sec_path_mab_type": strconv.Itoa(mab.SecPathMabType),
		"number_of_hops": strconv.Itoa(mab.NumberOfHops), "number_of_candidate_paths": strconv.Itoa(mab.NumberOfCandidatePaths),
		"experiment_type": strconv.Itoa(mab.ExperimentType),
	}
	if params.ConstellationConfig.LiREnabled && (types.IsSatellite(n.Type) || n.Type == types.NetworkNodeType_GroundStation) {
		result["lir_dynamic"] = "true"
		result["ipv4_service_address"] = fmt.Sprintf("198.19.0.%d", abstract.ID()+1)
		result["routing_table_type"] = "2"
	}
	if router, ok := abstract.ActualNode.(*nodes.Router); ok {
		result["enable_lir"] = "true"
		result["enable_path_validation"] = strconv.FormatBool(router.Options.PathValidationEnabled())
		result["enable_sec_path_mab"] = strconv.FormatBool(router.Options.SecPathMabEnabled(mab.Enabled))
	}
	if selection := params.NetworkConfig.Protocols; selection != nil && usesUnifiedRuntime(n.Type) &&
		(unifiedNodeRole(n.Type) == "router" || unifiedNodeRole(n.Type) == "chainmaker") {
		result["native_routing_mode"] = "marked"
		result["multipath_on_demand"] = strconv.FormatBool(selection.MultipathOnDemand && selection.PathValidation && selection.RoutingTableType == 3)
		result["enable_lir"] = strconv.FormatBool(selection.LiR)
		result["enable_path_validation"] = strconv.FormatBool(selection.PathValidation)
		result["enable_sec_path_mab"] = strconv.FormatBool(selection.SecPathMab != 0)
		result["mab_on_demand"] = strconv.FormatBool(unifiedNodeRole(n.Type) == "router" &&
			selection.PathValidation && selection.RoutingTableType != 3 && selection.SecPathMab == 0 && !selection.UsesChainMakerMAB())
		if n.Type == types.NetworkNodeType_ChainMakerNode || selection.UsesChainMakerMAB() {
			result["chainmaker_p2p"] = selection.ChainMakerP2P
		}
		if selection.UsesChainMakerMAB() {
			m := selection.ChainMakerMAB
			result["chainmaker_mab_mode"] = "all_peers"
			result["chainmaker_mab_batch_size"] = strconv.Itoa(m.BatchSize)
			result["chainmaker_mab_learning_rate"] = strconv.FormatFloat(m.LearningRate, 'g', -1, 64)
			result["chainmaker_mab_minimum_delivery_ratio"] = strconv.FormatFloat(m.MinimumDeliveryRatio, 'g', -1, 64)
			// The normalized struct contains only booleans and integers; marshaling cannot fail.
			probe, _ := json.Marshal(m.Probe)
			result["chainmaker_mab_probe"] = string(probe)
		}
	}
	if _, exists := result["enable_lir"]; !exists {
		result["enable_lir"] = result["enable_path_validation"] // Legacy constellation LiR selection.
	}
	result["enable_native_protocols"] = strconv.FormatBool(result["enable_lir"] == "true" || result["enable_path_validation"] == "true")
	return result
}

func unifiedNodeRole(nodeType types.NetworkNodeType) string {
	switch types.NormalizeNodeType(nodeType) {
	case types.NetworkNodeType_LirNode, types.NetworkNodeType_Router:
		return "router"
	case types.NetworkNodeType_Satellite:
		return "satellite"
	case types.NetworkNodeType_GroundStation:
		return "ground_station"
	case types.NetworkNodeType_ChainMakerNode:
		return "chainmaker"
	default:
		return ""
	}
}

func usesUnifiedRuntime(nodeType types.NetworkNodeType) bool {
	if nodeType == types.NetworkNodeType_ChainMakerNode {
		selection := configs.TopConfiguration.StartTopologyParams.NetworkConfig.Protocols
		return selection.UsesNativeChainMakerP2P()
	}
	return unifiedNodeRole(nodeType) != ""
}

func PopulateLiRRoutes(all []*node.AbstractNode, links *map[string]map[string]*link.AbstractLink, graph *simple.DirectedGraph, mode int) error {
	allRoutes := []nodeconfig.Route{}
	for _, abstract := range all {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		routes, err := GenerateLiRRoutes(abstract, links, graph)
		if err != nil {
			return err
		}
		n.Config.Routing["unicast"] = []nodeconfig.Route{}
		n.Config.Routing["multicast"] = []nodeconfig.Route{}
		if mode == int(types.TransmissionType_UNICAST) || mode == -1 || n.Config.Node["enable_lir"] == "true" ||
			n.Config.Node["enable_sec_path_mab"] == "true" {
			n.Config.Routing["unicast"] = routes
		}
		allRoutes = append(allRoutes, routes...)
	}
	for _, abstract := range all {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		if mode == -1 || (mode == int(types.TransmissionType_MULTICAST) && n.Id == 1) {
			n.Config.Routing["multicast"] = allRoutes
		}
	}
	return nil
}

func PopulateSRv6(abstract *node.AbstractNode, links *map[string]map[string]*link.AbstractLink, graph *simple.DirectedGraph) error {
	routes, destinations, lengths, err := GenerateSegmentRoutes(abstract, links, graph)
	if err != nil {
		return err
	}
	n, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return err
	}
	n.Config.SRv6.Routes, n.Config.SRv6.PathLengths = routes, lengths
	n.Config.SRv6.ServiceAddress = nodeconfig.SRv6Service(int(n.Type), n.Id)
	n.Config.SRv6.Destinations = map[string]nodeconfig.SRv6Destination{}
	for name, values := range destinations {
		n.Config.SRv6.Destinations[name] = nodeconfig.SRv6Destination{IPv6: values[0], Interface: values[1]}
	}
	return nil
}
