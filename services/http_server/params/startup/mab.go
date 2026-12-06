package startup

import (
	"fmt"

	"zhanghefan123/security_topology/services/http_server/params/mab"
)

// Peer configurations use complete simple paths; standalone experiments retain DAGs.
// Namespace defaults cover every peer; each peer is initialized with its own dimensions.
func deriveMabTopology(p *StartTopologyParams) error {
	if p.NetworkConfig.Protocols.UsesChainMakerMAB() {
		p.PathValidationParams.SecPathMabConfig.NumberOfHops = 0
		p.PathValidationParams.SecPathMabConfig.NumberOfCandidatePaths = 0
		for _, source := range p.TopologyParams.Nodes {
			if source.Type != "ChainMakerNode" {
				continue
			}
			for _, target := range p.TopologyParams.Nodes {
				if target.Type != "ChainMakerNode" || source.Index == target.Index {
					continue
				}
				a, b := fmt.Sprintf("ChainMakerNode-%d", source.Index), fmt.Sprintf("ChainMakerNode-%d", target.Index)
				candidates, err := mab.EnumerateSimplePaths(p.TopologyParams, a, b)
				if err != nil {
					return fmt.Errorf("%s → %s: %w", a, b, err)
				}
				settings := &p.PathValidationParams.SecPathMabConfig
				if candidates.MaxHops > settings.NumberOfHops {
					settings.NumberOfHops = candidates.MaxHops
				}
				if len(candidates.Paths) > settings.NumberOfCandidatePaths {
					settings.NumberOfCandidatePaths = len(candidates.Paths)
				}
			}
		}
		return nil
	}
	return deriveMabGraph(p)
}

// deriveMabGraph 只为旧实验写回 DAG 维度；节点对任务使用 CandidateSet。
func deriveMabGraph(p *StartTopologyParams) error {
	settings := &p.PathValidationParams.SecPathMabConfig
	settings.NumberOfHops, settings.NumberOfCandidatePaths = 0, 0
	hops, paths, err := mab.Dimensions(p.TopologyParams, *settings)
	if err != nil {
		return err
	}
	settings.NumberOfHops, settings.NumberOfCandidatePaths = hops, paths
	return nil
}
