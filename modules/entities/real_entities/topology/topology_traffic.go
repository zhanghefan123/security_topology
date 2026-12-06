package topology

import (
	"context"
	"fmt"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/trafficviz"
)

// HTTP 生命周期锁保护拓扑身份；Manager 持有节点和链路的副本。
func (t *Topology) TrafficManager() (*trafficviz.Manager, error) {
	t.trafficMu.Lock()
	defer t.trafficMu.Unlock()
	if t.trafficClosed {
		return nil, fmt.Errorf("拓扑正在停止，请等待清理完成")
	}
	if t.traffic != nil {
		return t.traffic, nil
	}
	nodes := []trafficviz.Node{}
	for _, abstract := range t.AllAbstractNodes {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return nil, err
		}
		if n.Pid <= 0 {
			return nil, fmt.Errorf("节点 %s 尚未运行", n.ContainerName)
		}
		port, err := nodeconfig.TrafficControlPort(n.Config)
		if err != nil {
			return nil, err
		}
		entry := trafficviz.Node{Name: n.ContainerName, Label: n.ContainerName, PID: n.Pid, Port: port, Endpoint: port > 0}
		if n.Config != nil {
			values := n.Config.Node
			entry.MultipathOnDemand = values["multipath_on_demand"] == "true"
			for _, endpoint := range n.Config.Endpoints {
				if endpoint.Name == n.ContainerName && endpoint.ChainMakerP2PPort > 0 {
					entry.P2P = &trafficviz.P2PEndpoint{Address: endpoint.IPv4,
						Port: endpoint.ChainMakerP2PPort, Network: values["chainmaker_p2p"]}
					break
				}
			}
			entry.SecPathMab = values["mab_on_demand"] == "true"
			entry.IPv4 = values["enable_frr"] == "true" && (values["ospf_version"] == "ospfv2" || values["ospf_version"] == "dual")
			entry.IPv6 = values["enable_frr"] == "true" && (values["ospf_version"] == "ospfv3" || values["ospf_version"] == "dual")
			entry.SRv6 = values["enable_srv6"] == "true"
			entry.LiR = values["enable_lir"] == "true" &&
				values["lir_dynamic"] != "true" && values["routing_table_type"] == "2"
			entry.PathValidation = values["enable_path_validation"] == "true" &&
				values["lir_dynamic"] != "true" && values["routing_table_type"] == "2"
			if values["enable_path_validation"] == "true" && values["lir_dynamic"] != "true" && values["routing_table_type"] == "3" {
				switch values["multipath_routing_type"] {
				case "1":
					entry.Multipath = "ATLAS"
				case "2":
					if values["selir_type"] == "1" || values["selir_type"] == "2" {
						entry.Multipath = "MULTIPATH_SELIR"
					}
				}
				entry.MultipathTargets = configuredMultipathTargets(n.Config, entry.Multipath)
			}
		}
		nodes = append(nodes, entry)
	}
	links := []trafficviz.Link{}
	for _, l := range t.Links {
		if l.SourceInterface == nil || l.TargetInterface == nil {
			continue
		}
		key := l.SourceInterface.EdgeID
		if key == "" {
			key = fmt.Sprintf("link:%d:%s:%s", l.Id, l.SourceContainerName, l.TargetContainerName)
		}
		links = append(links, trafficviz.Link{Key: key, Source: l.SourceContainerName, Target: l.TargetContainerName,
			SourceInterface: l.SourceInterface.IfName, TargetInterface: l.TargetInterface.IfName})
	}
	t.traffic = trafficviz.New(context.Background(), configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress, nodes,
		func() []trafficviz.Link { return append([]trafficviz.Link(nil), links...) })
	t.traffic.SetMABPlanner(t.prepareManualMAB)
	t.traffic.SetMultipathPlanner(t.planMultipath)
	return t.traffic, nil
}

// 只将源端实际配置的目的提供给页面，中间节点不因此获得任意多路径发送能力。
func configuredMultipathTargets(cfg *nodeconfig.Config, protocol string) []string {
	localID := 0
	for _, endpoint := range cfg.Endpoints {
		if endpoint.Name == cfg.Node["container_name"] {
			localID = endpoint.GraphNodeID
		}
	}
	targets := map[int]bool{}
	if protocol == "ATLAS" {
		for _, row := range cfg.Multipath["source_segments"] {
			if len(row) >= 7 && row[4] >= 2 && row[5] == localID {
				targets[row[1]] = true
			}
		}
	} else if protocol == "MULTIPATH_SELIR" {
		for _, row := range cfg.Routing["multipath"] {
			if row.Source == localID && len(row.NodeIDs) > 0 {
				targets[row.Destination] = true
			}
		}
	}
	names := []string{}
	for _, endpoint := range cfg.Endpoints {
		if endpoint.GraphNodeID != localID && targets[endpoint.GraphNodeID] {
			names = append(names, endpoint.Name)
		}
	}
	return names
}

// 等待两端任务及采集器退出后才能移除容器网络命名空间。
func (t *Topology) CloseTraffic() {
	t.trafficMu.Lock()
	t.trafficClosed = true
	m := t.traffic
	t.trafficMu.Unlock()
	if m != nil {
		m.Close()
	}
}
