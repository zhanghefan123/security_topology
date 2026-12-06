package controller

import "sort"

// Adjacency groups protocol-filtered directed edges and sorts each outgoing
// list. Callers define deterministic tie-breaking using their node/edge IDs.
func Adjacency[N comparable, E any](edges []E, from func(E) N, less func(E, E) bool) map[N][]E {
	adj := make(map[N][]E)
	for _, edge := range edges {
		node := from(edge)
		adj[node] = append(adj[node], edge)
	}
	for node := range adj {
		out := adj[node]
		sort.Slice(out, func(i, j int) bool { return less(out[i], out[j]) })
	}
	return adj
}

// ShortestPaths uses cost=1 for every edge. Source and unreachable destinations
// are omitted. A non-positive maxHops means no additional hop limit. Each path
// has its own slice; callers may retain it across reconciliation iterations.
func ShortestPaths[N comparable, E any](source N, adj map[N][]E, target func(E) N, maxHops int) map[N][]E {
	paths := make(map[N][]E)
	seen := map[N]bool{source: true}
	queue := []N{source}
	for i := 0; i < len(queue); i++ {
		at := queue[i]
		if maxHops > 0 && len(paths[at]) >= maxHops {
			continue
		}
		for _, edge := range adj[at] {
			to := target(edge)
			if seen[to] {
				continue
			}
			seen[to] = true
			path := make([]E, len(paths[at])+1)
			copy(path, paths[at])
			path[len(path)-1] = edge
			paths[to] = path
			queue = append(queue, to)
		}
	}
	return paths
}
