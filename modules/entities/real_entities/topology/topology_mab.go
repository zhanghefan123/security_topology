package topology

import (
	"encoding/json"
	"fmt"
	"strconv"

	"zhanghefan123/security_topology/modules/entities/real_entities/online/params"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/trafficviz"
	"zhanghefan123/security_topology/services/http_server/params/mab"
)

// 从实际出接口生成学习图，平行边保留各自 edge_id；反向接口只用于回程。
func (t *Topology) prepareMabLearning() error {
	if !t.TopologyStartParams.PathValidationParams.SecPathMabConfig.Enabled {
		return nil
	}
	if t.TopologyStartParams.NetworkConfig.Protocols.UsesChainMakerMAB() {
		return t.prepareChainMakerMAB()
	}
	t.mabSource, t.mabTarget = "", ""
	nodes := map[string]params.SimNodeParam{}
	incoming, outgoing := map[string]int{}, map[string]int{}
	for _, a := range t.AllAbstractNodes {
		n, err := a.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		if n.Config.Node["enable_sec_path_mab"] != "true" {
			return fmt.Errorf("页面 MAB 拓扑仅支持全部启用 MAB 的路由节点")
		}
		id, err := strconv.Atoi(n.Config.Node["graph_node_id"])
		if err != nil {
			return err
		}
		nodes[n.ContainerName] = params.SimNodeParam{Index: id, Type: "PathValidationRouter"}
	}
	for _, l := range t.Links {
		outgoing[l.SourceContainerName]++
		incoming[l.TargetContainerName]++
	}
	for name := range nodes {
		if incoming[name] == 0 {
			if t.mabSource != "" {
				return fmt.Errorf("MAB 需要唯一源节点")
			}
			t.mabSource = name
		}
		if outgoing[name] == 0 {
			if t.mabTarget != "" {
				return fmt.Errorf("MAB 需要唯一目标节点")
			}
			t.mabTarget = name
		}
	}
	if t.mabSource == "" || t.mabTarget == "" || nodes[t.mabSource].Index != 1 {
		return fmt.Errorf("MAB 需要图节点 ID 为 1 的唯一源节点以及唯一目标节点")
	}
	graph := params.GraphParams{SourceDestParams: &params.SourceDestParams{Source: "EndHost-1", Destination: fmt.Sprintf("EndHost-%d", nodes[t.mabTarget].Index)}}
	for _, a := range t.AllAbstractNodes {
		n, _ := a.GetNormalNodeFromAbstractNode()
		p := nodes[n.ContainerName]
		if n.ContainerName == t.mabSource || n.ContainerName == t.mabTarget {
			p.Type = "EndHost"
		}
		nodes[n.ContainerName] = p
		graph.Nodes = append(graph.Nodes, p)
		for i := range n.Config.Interfaces {
			if n.Config.Interfaces[i].EdgeFault == nil {
				n.Config.Interfaces[i].EdgeFault = &nodeconfig.EdgeFault{}
			}
		}
	}
	for _, l := range t.Links {
		n, _ := t.AbstractNodesMap[l.SourceContainerName].GetNormalNodeFromAbstractNode()
		for _, row := range n.Config.Interfaces {
			if row.EdgeID == l.SourceInterface.EdgeID {
				graph.Edges = append(graph.Edges, params.SimLinkParam{EdgeID: row.EdgeID, Fault: row.EdgeFault, SourceNode: nodes[l.SourceContainerName], TargetNode: nodes[l.TargetContainerName]})
			}
		}
	}
	if len(graph.Edges) != len(t.Links) {
		return fmt.Errorf("MAB 链路与实际出接口不一致")
	}
	source, _ := t.AbstractNodesMap[t.mabSource].GetNormalNodeFromAbstractNode()
	if source.Id != 1 {
		return fmt.Errorf("MAB 学习源必须同时是 Router-1 和图节点 1")
	}
	source.Config.Learning.Interfaces = nil
	for _, a := range t.AllAbstractNodes {
		n, _ := a.GetNormalNodeFromAbstractNode()
		source.Config.Learning.Interfaces = append(source.Config.Learning.Interfaces, n.Config.Interfaces...)
	}
	data, err := json.Marshal(graph)
	if err != nil {
		return err
	}
	source.Config.Learning.Topology = data
	return nil
}

// 自动为每个 ChainMaker 的每个目标生成全部简单路径，保留真实有向接口。
func (t *Topology) prepareChainMakerMAB() error {
	t.mabSource, t.mabTarget = "", ""
	for _, source := range t.ChainmakerNodes {
		source.Config.Learning.Peers = map[string]json.RawMessage{}
		for _, target := range t.ChainmakerNodes {
			if source == target {
				continue
			}
			candidates, err := mab.EnumerateSimplePaths(t.TopologyStartParams.TopologyParams, source.ContainerName, target.ContainerName)
			if err != nil {
				return err
			}
			learning, err := t.mabLearningForPair(candidates, source.ContainerName, target.ContainerName)
			if err != nil {
				return err
			}
			source.Config.Learning.Peers[target.ContainerName] = learning.Topology
		}
		// All peer graphs share the physical interface inventory.
		source.Config.Learning.Interfaces = nil
		for _, a := range t.AllAbstractNodes {
			n, err := a.GetNormalNodeFromAbstractNode()
			if err != nil {
				return err
			}
			for _, row := range n.Config.Interfaces {
				if row.EdgeFault == nil {
					row.EdgeFault = &nodeconfig.EdgeFault{}
				}
				source.Config.Learning.Interfaces = append(source.Config.Learning.Interfaces, row)
			}
		}
	}
	return nil
}

// Build a task snapshot without changing startup configuration or another task.
func (t *Topology) prepareManualMAB(source, target string) (*trafficviz.MABPlan, error) {
	candidates, err := mab.EnumerateSimplePaths(t.TopologyStartParams.TopologyParams, source, target)
	if err != nil {
		return nil, err
	}
	for name := range candidates.Nodes {
		a := t.AbstractNodesMap[name]
		if a == nil {
			return nil, fmt.Errorf("unknown MAB node %s", name)
		}
		n, err := a.GetNormalNodeFromAbstractNode()
		if err != nil {
			return nil, err
		}
		if n.Config == nil || n.Config.Node["mab_on_demand"] != "true" {
			return nil, fmt.Errorf("node %s does not support task MAB", name)
		}
	}
	learning, err := t.mabLearningForPair(candidates, source, target)
	if err != nil {
		return nil, err
	}
	return &trafficviz.MABPlan{Learning: *learning, Hops: candidates.MaxHops, Paths: len(candidates.Paths)}, nil
}

// Both automatic peers and manual transfers use real outgoing interface IDs.
func (t *Topology) mabLearningForPair(candidates *mab.CandidateSet, source, target string) (*nodeconfig.Learning, error) {
	nodes := map[string]params.SimNodeParam{}
	names := map[int]string{}
	learning := &nodeconfig.Learning{Interfaces: []nodeconfig.Interface{}}
	graph := params.GraphParams{PathModel: "simple_paths_v1", CandidatePaths: candidates.Paths}
	for _, a := range t.AllAbstractNodes {
		n, err := a.GetNormalNodeFromAbstractNode()
		if err != nil {
			return nil, err
		}
		if !candidates.Nodes[n.ContainerName] {
			continue
		}
		id, err := strconv.Atoi(n.Config.Node["graph_node_id"])
		if err != nil {
			return nil, err
		}
		p := params.SimNodeParam{Index: id, Type: "PathValidationRouter"}
		if n.ContainerName == source || n.ContainerName == target {
			p.Type = "EndHost"
		}
		nodes[n.ContainerName], names[id] = p, n.ContainerName
		graph.Nodes = append(graph.Nodes, p)
		for _, row := range n.Config.Interfaces {
			if row.EdgeFault == nil {
				row.EdgeFault = &nodeconfig.EdgeFault{}
			}
			learning.Interfaces = append(learning.Interfaces, row)
		}
	}
	graph.SourceDestParams = &params.SourceDestParams{
		Source:      fmt.Sprintf("EndHost-%d", nodes[source].Index),
		Destination: fmt.Sprintf("EndHost-%d", nodes[target].Index),
	}
	interfaces := learning.Interfaces
	learning.Interfaces = []nodeconfig.Interface{}
	for _, row := range interfaces {
		if names[row.TargetNodeID] == "" {
			continue
		}
		learning.Interfaces = append(learning.Interfaces, row)
		a, b := names[row.SourceNodeID], names[row.TargetNodeID]
		edge, used := candidates.Edges[row.EdgeID]
		if !used {
			continue
		}
		if edge.Source != a || edge.Target != b {
			return nil, fmt.Errorf("MAB interface %s differs from candidate direction", row.EdgeID)
		}
		if row.LinkID < 1 || row.LinkID > 255 {
			return nil, fmt.Errorf("MAB edge %s link_id must be 1..255", row.EdgeID)
		}
		graph.Edges = append(graph.Edges, params.SimLinkParam{EdgeID: row.EdgeID, Fault: row.EdgeFault, SourceNode: nodes[a], TargetNode: nodes[b]})
	}
	if len(graph.Edges) != len(candidates.Edges) {
		return nil, fmt.Errorf("MAB candidates do not match installed outgoing interfaces")
	}
	data, err := json.Marshal(graph)
	if err != nil {
		return nil, err
	}
	learning.Topology = data
	return learning, nil
}
