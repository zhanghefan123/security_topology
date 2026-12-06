package mab

import (
	"fmt"

	"zhanghefan123/security_topology/services/http_server/params/path_validation"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

// Dimensions 返回候选图的最大真实跳数和路径数量，不修改输入配置。
// 仅供旧实验使用，保留节点开关和绘制方向；节点对任务使用 CandidateSet。
// 路径可具有不同跳数，最大跳数用于算法补齐，平行边分别计数。
func Dimensions(graph topologyparams.TopologyParams, settings path_validation.SecPathMabParams) (int, int, error) {
	if settings.ExperimentType != 0 && settings.ExperimentType != 1 {
		return 0, 0, fmt.Errorf("secure_path_bandit.experiment_type must be 0 (regret) or 1 (throughput)")
	}
	key := func(n topologyparams.NodeParam) string { return fmt.Sprintf("%s-%d", n.Type, n.Index) }
	nodes := map[string]bool{}
	for _, n := range graph.Nodes {
		if n.IsRouter() && n.SecPathMabEnabled(settings.Enabled) {
			nodes[key(n)] = true
		}
	}
	if len(nodes) == 0 {
		return 0, 0, nil
	}
	out := map[string][]string{}
	indegree := map[string]int{}
	edges := 0
	for _, link := range graph.Links {
		a, b := key(link.SourceNode), key(link.TargetNode)
		if !nodes[a] || !nodes[b] {
			continue
		}

		out[a] = append(out[a], b)
		indegree[b]++
		edges++
	}
	var roots, sinks []string
	for n := range nodes {
		if indegree[n] == 0 {
			roots = append(roots, n)
		}
		if len(out[n]) == 0 {
			sinks = append(sinks, n)
		}
	}
	if len(roots) != 1 || len(sinks) != 1 || edges == 0 || edges > 127 {
		return 0, 0, fmt.Errorf("MAB graph requires one source, one destination and 1..127 forward edges")
	}
	depth := map[string]int{roots[0]: 0}
	paths := map[string]int{roots[0]: 1}
	queue := append([]string(nil), roots...)
	for i := 0; i < len(queue); i++ {
		n := queue[i]
		for _, next := range out[n] {
			d := depth[n] + 1
			if d > MaxCandidateHops {
				return 0, 0, fmt.Errorf("MAB paths exceed the 8-bit node-ID range")
			}
			if d > depth[next] {
				depth[next] = d
			}
			paths[next] += paths[n]
			if paths[next] > 1124 {
				return 0, 0, fmt.Errorf("MAB graph exceeds 1124 candidate paths")
			}
			indegree[next]--
			if indegree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	if len(queue) != len(nodes) {
		return 0, 0, fmt.Errorf("MAB graph must be an acyclic source-destination graph")
	}
	return depth[sinks[0]], paths[sinks[0]], nil
}
