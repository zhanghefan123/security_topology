// Package multipath plans task-scoped, loop-free forwarding over installed interfaces.
package multipath

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

const MaxPaths = 16
const searchBudget = 20000

type Node struct {
	Name       string
	ID         int
	Interfaces []nodeconfig.Interface
}
type Tables struct {
	Multipath map[string][][]int `json:"multipath"`
	Routes    []nodeconfig.Route `json:"routes"`
}
type Plan struct {
	Protocol    string             `json:"protocol"`
	Source      string             `json:"source"`
	Target      string             `json:"target"`
	Requested   int                `json:"requested_paths"`
	Paths       [][]string         `json:"paths"`
	Edges       [][2]string        `json:"dag_edges"`
	Note        string             `json:"note,omitempty"`
	HeaderBytes int                `json:"header_bytes"`
	Nodes       map[string]*Tables `json:"-"`
}

// Build 按跳数稳定枚举简单路径；预算同时限制展开次数和排队状态数量。
// 每次纳入路径都检查边并集，保证单条路径和最终转发图同时无环。
func Build(ctx context.Context, nodes []Node, source, target, protocol string, k int) (*Plan, error) {
	if k < 1 || k > MaxPaths || source == target || (protocol != "ATLAS" && protocol != "MULTIPATH_SELIR") {
		return nil, fmt.Errorf("invalid multipath request (K must be 1..%d)", MaxPaths)
	}
	byName, byID := map[string]Node{}, map[int]string{}
	for _, n := range nodes {
		if n.ID < 1 || n.ID > 255 || byID[n.ID] != "" || byName[n.Name].Name != "" {
			return nil, fmt.Errorf("invalid or duplicate graph node ID: %s", n.Name)
		}
		byName[n.Name], byID[n.ID] = n, n.Name
	}
	if byName[source].Name == "" || byName[target].Name == "" {
		return nil, fmt.Errorf("source/target lacks multipath capability")
	}
	adj := map[string][]string{}
	for _, n := range nodes {
		seen := map[string]bool{}
		for _, it := range n.Interfaces {
			peer := byID[it.TargetNodeID]
			if peer == "" {
				continue
			}
			if it.SourceNodeID != n.ID || it.LinkID < 1 || it.LinkID > 255 || peer == n.Name {
				return nil, fmt.Errorf("invalid outgoing interface on %s", n.Name)
			}
			if seen[peer] {
				return nil, fmt.Errorf("parallel links %s -> %s are not supported by Atlas next-node lookup", n.Name, peer)
			}
			seen[peer] = true
			adj[n.Name] = append(adj[n.Name], peer)
		}
		sort.Strings(adj[n.Name])
	}
	// 排除无法到达目的的节点，避免无关分支耗尽枚举预算。
	reachable := map[string]bool{target: true}
	for changed := true; changed; {
		changed = false
		for a, bs := range adj {
			for _, b := range bs {
				if reachable[b] && !reachable[a] {
					reachable[a] = true
					changed = true
				}
			}
		}
	}
	if !reachable[source] {
		return nil, fmt.Errorf("%s cannot reach %s through protocol-enabled nodes", source, target)
	}
	p := &Plan{Protocol: protocol, Source: source, Target: target, Requested: k, Nodes: map[string]*Tables{}}
	dag := map[[2]string]bool{}
	queue := [][]string{{source}}
	limited := false
	for head := 0; head < len(queue) && len(p.Paths) < k; head++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		route := queue[head]
		last := route[len(route)-1]
		if last == target {
			trial := map[[2]string]bool{}
			for e := range dag {
				trial[e] = true
			}
			for i := 1; i < len(route); i++ {
				trial[[2]string{route[i-1], route[i]}] = true
			}
			if acyclic(trial) {
				dag = trial
				p.Paths = append(p.Paths, route)
			}
			continue
		}
		if len(route) >= 33 {
			limited = true
			continue
		}
		for _, next := range adj[last] {
			if !reachable[next] || contains(route, next) {
				continue
			}
			if len(queue) >= searchBudget {
				limited = true
				continue
			}
			r := append(append([]string(nil), route...), next)
			queue = append(queue, r)
		}
	}
	if len(p.Paths) == 0 {
		return nil, fmt.Errorf("no path found within search budget (%d states, 32 hops)", searchBudget)
	}
	if len(p.Paths) < k {
		p.Note = fmt.Sprintf("请求 %d 条，采用 %d 条无环相容路径", k, len(p.Paths))
	}
	if limited {
		p.Note += "；达到枚举预算或跳数上限，结果不代表全部可行路径"
	}
	for e := range dag {
		p.Edges = append(p.Edges, e)
	}
	sort.Slice(p.Edges, func(i, j int) bool { return strings.Join(p.Edges[i][:], "\x00") < strings.Join(p.Edges[j][:], "\x00") })
	// 所有协议节点均参与部署，清除上一任务已不在当前 DAG 中的状态。
	for _, n := range nodes {
		p.Nodes[n.Name] = &Tables{Multipath: map[string][][]int{"path_count": {{len(p.Paths)}}, "relationships": {}, "output_links": {}, "source_segments": {}, "intermediate_segments": {}}, Routes: []nodeconfig.Route{}}
	}
	if protocol == "ATLAS" {
		if err := compileAtlas(p, byName); err != nil {
			return nil, err
		}
	} else {
		compileSELIR(p, byName)
	}
	return p, nil
}

func contains(path []string, name string) bool {
	for _, n := range path {
		if n == name {
			return true
		}
	}
	return false
}
func acyclic(edges map[[2]string]bool) bool {
	degree := map[string]int{}
	adj := map[string][]string{}
	for e := range edges {
		if _, ok := degree[e[0]]; !ok {
			degree[e[0]] = 0
		}
		degree[e[1]]++
		adj[e[0]] = append(adj[e[0]], e[1])
	}
	q := []string{}
	for n, d := range degree {
		if d == 0 {
			q = append(q, n)
		}
	}
	for i := 0; i < len(q); i++ {
		for _, b := range adj[q[i]] {
			degree[b]--
			if degree[b] == 0 {
				q = append(q, b)
			}
		}
	}
	return len(q) == len(degree)
}
func outgoing(n Node, target int) int {
	for _, it := range n.Interfaces {
		if it.TargetNodeID == target {
			return it.LinkID
		}
	}
	return 0
}
func compileSELIR(p *Plan, nodes map[string]Node) {
	mappings := map[string]map[string][]int{}
	for index, path := range p.Paths {
		r := nodeconfig.Route{Source: nodes[p.Source].ID, Destination: nodes[p.Target].ID, LinkIDs: []int{}, NodeIDs: []int{}}
		for i := 1; i < len(path); i++ {
			a, b := path[i-1], path[i]
			r.LinkIDs = append(r.LinkIDs, outgoing(nodes[a], nodes[b].ID))
			r.NodeIDs = append(r.NodeIDs, nodes[b].ID)
			if mappings[a] == nil {
				mappings[a] = map[string][]int{}
			}
			mappings[a][b] = append(mappings[a][b], index+1)
		}
		p.Nodes[p.Source].Routes = append(p.Nodes[p.Source].Routes, r)
	}
	for a, targets := range mappings {
		names := []string{}
		for b := range targets {
			names = append(names, b)
		}
		sort.Strings(names)
		for _, b := range names {
			row := []int{nodes[a].ID, nodes[b].ID, len(targets[b])}
			row = append(row, targets[b]...)
			p.Nodes[a].Multipath["relationships"] = append(p.Nodes[a].Multipath["relationships"], row)
		}
	}
	// PPF 大小在节点端依据实际 Bloom filter 配置补充并校验。
	p.HeaderBytes = 68 + (len(p.Paths)+7)/8 + 16*len(p.Paths)
}
func pathKey(path []int) string {
	ss := make([]string, len(path))
	for i, n := range path {
		ss[i] = strconv.Itoa(n)
	}
	return strings.Join(ss, ",")
}
