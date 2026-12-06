package mab

import (
	"fmt"
	"sort"

	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

const (
	MaxCandidateHops  = (1 << 8) - 2 // 非零 8 位节点 ID，需为源节点留一个编号
	MaxCandidatePaths = 1124
	MaxCandidateEdges = 127
	maxSearchSteps    = 1000000
)

// CandidateSet contains every simple path for an ordered endpoint pair.
// Edge IDs identify real outgoing interfaces, including reverse and parallel edges.
type CandidateSet struct {
	Nodes   map[string]bool
	Edges   map[string]DirectedEdge
	Paths   [][]string
	MaxHops int
}

type DirectedEdge struct{ ID, Source, Target string }

// EnumerateSimplePaths does not filter node types or silently truncate candidates.
// The physical graph may contain cycles; individual paths cannot repeat a node.
func EnumerateSimplePaths(graph topologyparams.TopologyParams, source, target string) (*CandidateSet, error) {
	name := func(n topologyparams.NodeParam) string { return fmt.Sprintf("%s-%d", n.Type, n.Index) }
	adjacent := map[string][]DirectedEdge{}
	for _, n := range graph.Nodes {
		key := name(n)
		if _, exists := adjacent[key]; exists {
			return nil, fmt.Errorf("duplicate MAB node %s", key)
		}
		adjacent[key] = nil
	}
	if _, ok := adjacent[source]; !ok {
		return nil, fmt.Errorf("unknown MAB source %s", source)
	}
	if _, ok := adjacent[target]; !ok {
		return nil, fmt.Errorf("unknown MAB target %s", target)
	}
	if source == target {
		return nil, fmt.Errorf("MAB source and target must differ")
	}
	identities := map[string]bool{}
	for _, link := range graph.Links {
		a, b := name(link.SourceNode), name(link.TargetNode)
		if _, ok := adjacent[a]; !ok {
			return nil, fmt.Errorf("unknown MAB link source %s", a)
		}
		if _, ok := adjacent[b]; !ok {
			return nil, fmt.Errorf("unknown MAB link target %s", b)
		}
		if link.EdgeID == "" {
			return nil, fmt.Errorf("MAB links require edge_id; save the topology again")
		}
		for _, edge := range []DirectedEdge{{link.EdgeID, a, b}, {link.EdgeID + "/reverse", b, a}} {
			if identities[edge.ID] {
				return nil, fmt.Errorf("duplicate MAB edge_id %s", edge.ID)
			}
			identities[edge.ID] = true
			adjacent[edge.Source] = append(adjacent[edge.Source], edge)
		}
	}
	for node := range adjacent {
		sort.Slice(adjacent[node], func(i, j int) bool { return adjacent[node][i].ID < adjacent[node][j].ID })
	}
	result := &CandidateSet{Nodes: map[string]bool{}, Edges: map[string]DirectedEdge{}}
	visited := map[string]bool{source: true}
	steps := 0
	var visit func(string, []DirectedEdge) error
	visit = func(current string, path []DirectedEdge) error {
		steps++
		if steps > maxSearchSteps {
			return fmt.Errorf("MAB simple-path search exceeds %d steps; candidates were not truncated", maxSearchSteps)
		}
		if current == target {
			if len(path) > MaxCandidateHops {
				return fmt.Errorf("MAB simple path exceeds %d real hops; candidates were not truncated", MaxCandidateHops)
			}
			if len(result.Paths) >= MaxCandidatePaths {
				return fmt.Errorf("MAB exceeds %d simple paths; candidates were not truncated", MaxCandidatePaths)
			}
			ids := make([]string, len(path))
			for i, edge := range path {
				ids[i] = edge.ID
				result.Nodes[edge.Source], result.Nodes[edge.Target] = true, true
				result.Edges[edge.ID] = edge
			}
			if len(result.Edges) > MaxCandidateEdges {
				return fmt.Errorf("MAB candidates use more than %d directed edges", MaxCandidateEdges)
			}
			result.Paths = append(result.Paths, ids)
			if len(path) > result.MaxHops {
				result.MaxHops = len(path)
			}
			return nil
		}
		for _, edge := range adjacent[current] {
			if visited[edge.Target] {
				continue
			}
			visited[edge.Target] = true
			if err := visit(edge.Target, append(path, edge)); err != nil {
				return err
			}
			delete(visited, edge.Target)
		}
		return nil
	}
	if err := visit(source, nil); err != nil {
		return nil, fmt.Errorf("%s -> %s: %w", source, target, err)
	}
	if len(result.Paths) == 0 {
		return nil, fmt.Errorf("MAB source %s cannot reach %s", source, target)
	}
	return result, nil
}
