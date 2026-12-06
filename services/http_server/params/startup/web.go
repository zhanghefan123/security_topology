package startup

import (
	"fmt"

	"zhanghefan123/security_topology/services/http_server/params/network"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

// WebStartTopologyParams is the small, flat request sent by the Web clients.
// Pointers distinguish omitted overrides from explicit false/zero values.
// network_env and access_link_bandwidth are intentionally not consumed.
type WebStartTopologyParams struct {
	Protocols            *network.Protocols         `json:"protocols"`
	BlockchainType       *string                    `json:"blockchain_type"`
	ConsensusType        *string                    `json:"consensus_type"`
	ConsensusNodeCpu     *float64                   `json:"consensus_node_cpu"`
	ConsensusNodeMemory  *float64                   `json:"consensus_node_memory"`
	ConsensusThreadCount *int                       `json:"consensus_thread_count"`
	Nodes                []topologyparams.NodeParam `json:"nodes"`
	Links                []topologyparams.LinkParam `json:"links"`
}

// MergeWebStartTopologyParams returns a fresh, unprocessed full spec.
// Neither the defaults nor the request may be mutated by a subsequent start.
func MergeWebStartTopologyParams(defaults *StartTopologyParams, request *WebStartTopologyParams) (*StartTopologyParams, error) {
	if request == nil {
		return nil, fmt.Errorf("topology must contain at least one node")
	}
	merged, err := mergeTopologyDefaults(defaults, &topologyparams.TopologyParams{
		Nodes: request.Nodes, Links: request.Links, Protocols: request.Protocols,
	})
	if err != nil {
		return nil, err
	}
	if request.ConsensusNodeCpu != nil && *request.ConsensusNodeCpu < 0 ||
		request.ConsensusNodeMemory != nil && *request.ConsensusNodeMemory < 0 ||
		request.ConsensusThreadCount != nil && *request.ConsensusThreadCount < 0 {
		return nil, fmt.Errorf("CPU, memory and consensus thread count must not be negative")
	}

	basic := &merged.BlockChainParams.BasicBlockChainParmas
	if request.BlockchainType != nil {
		basic.BlockchainTypeStr = *request.BlockchainType
	}
	if request.ConsensusType != nil {
		basic.ConsensusType = *request.ConsensusType
	}
	if request.ConsensusThreadCount != nil {
		basic.ConsensusThreadCount = *request.ConsensusThreadCount
	}
	if request.ConsensusNodeCpu != nil {
		merged.ResourcesConfig.CpuLimit = *request.ConsensusNodeCpu
	}
	if request.ConsensusNodeMemory != nil {
		merged.ResourcesConfig.MemoryLimit = *request.ConsensusNodeMemory
	}
	return merged, nil
}
