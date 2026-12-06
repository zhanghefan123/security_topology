package params

import "zhanghefan123/security_topology/modules/nodeconfig"

type GraphParams struct {
	PathModel            string               `json:"path_model,omitempty"`
	CandidatePaths       [][]string           `json:"candidate_paths,omitempty"` // Ordered real edge IDs; array index + 1 is the path ID.
	SourceDestParams     *SourceDestParams    `json:"source_dest_params"`
	KShortestPathParamas *KShortestPathParmas `json:"k_shortest_path_params"`
	Nodes                []SimNodeParam       `json:"nodes"`
	Edges                []SimLinkParam       `json:"edges"`
	CoveragePaths        []string             `json:"coverage_paths"`
	AvailablePaths       []string             `json:"available_paths"` // 可行的路径
}

// SourceDestParams 图的源节点和目的节点的参数
type SourceDestParams struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

// KShortestPathParmas KShortestPath算法的参数
type KShortestPathParmas struct {
	NumberOfPaths int     `json:"number_of_paths"`
	LimitOfCost   float64 `json:"limit_of_cost"`
}

// SimNodeParam 模拟节点的参数
type SimNodeParam struct {
	Index int    `json:"index"`
	Type  string `json:"type"`
}

// RatioDistribution 丢包/篡改包的概率分布
type RatioDistribution struct {
	Start float64 `json:"start"` // 起始值
	End   float64 `json:"end"`   // 结束值
}

// SimLinkParam 模拟链路的参数
type SimLinkParam struct {
	EdgeID     string                `json:"edge_id"`
	Fault      *nodeconfig.EdgeFault `json:"fault"`
	SourceNode SimNodeParam          `json:"source_node"` // 链路的源节点
	TargetNode SimNodeParam          `json:"target_node"` // 链路的目的节点
}
