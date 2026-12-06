package multipath

import (
	"context"
	"reflect"
	"testing"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// 名称编号故意不同于 graph ID，双向接口编号也不同。
func exampleNodes() []Node {
	ns := []Node{}
	for i := 0; i < 8; i++ {
		ns = append(ns, Node{Name: []string{"Router-21", "Router-22", "Router-23", "Router-24", "Router-25", "Router-26", "Router-27", "Router-28"}[i], ID: i + 1})
	}
	link := 1
	for _, e := range [][2]int{{1, 2}, {1, 3}, {2, 4}, {2, 5}, {4, 7}, {5, 7}, {3, 6}, {6, 8}, {7, 8}} {
		for _, d := range [][2]int{e, {e[1], e[0]}} {
			ns[d[0]-1].Interfaces = append(ns[d[0]-1].Interfaces, nodeconfig.Interface{SourceNodeID: d[0], TargetNodeID: d[1], LinkID: link})
			link++
		}
	}
	return ns
}

func TestScreenshotTopologyBothProtocols(t *testing.T) {
	for _, protocol := range []string{"ATLAS", "MULTIPATH_SELIR"} {
		p, err := Build(context.Background(), exampleNodes(), "Router-21", "Router-28", protocol, 8)
		if err != nil {
			t.Fatal(protocol, err)
		}
		if len(p.Paths) != 3 {
			t.Fatalf("%s: paths=%v", protocol, p.Paths)
		}
		edges := map[[2]string]bool{}
		for _, e := range p.Edges {
			edges[e] = true
		}
		if !acyclic(edges) {
			t.Fatal("cyclic union")
		}
		q, err := Build(context.Background(), exampleNodes(), "Router-21", "Router-28", protocol, 8)
		if err != nil || !reflect.DeepEqual(p, q) {
			t.Fatal("planning is not deterministic", err)
		}
		if protocol == "MULTIPATH_SELIR" {
			routes := p.Nodes["Router-21"].Routes
			if len(routes) != 3 || routes[0].Source != 1 || routes[0].Destination != 8 {
				t.Fatal("graph IDs were replaced with name suffixes")
			}
			if got := p.Nodes["Router-22"].Multipath["relationships"]; len(got) != 2 {
				t.Fatalf("missing split mappings: %v", got)
			}
		}
	}
}

func TestReverseUsesOutgoingInterfaces(t *testing.T) {
	nodes := exampleNodes()
	p, err := Build(context.Background(), nodes, "Router-28", "Router-21", "MULTIPATH_SELIR", 3)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int]Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	for _, r := range p.Nodes["Router-28"].Routes {
		from := r.Source
		for i, to := range r.NodeIDs {
			if r.LinkIDs[i] != outgoing(byID[from], to) {
				t.Fatal("wrong outgoing link direction")
			}
			from = to
		}
	}
}

func TestRejectUnionCycle(t *testing.T) {
	edges := map[[2]string]bool{{"S", "A"}: true, {"A", "B"}: true, {"B", "T"}: true, {"S", "B"}: true, {"B", "A"}: true, {"A", "T"}: true}
	if acyclic(edges) {
		t.Fatal("individually simple paths can form a cycle")
	}
	p, err := Build(context.Background(), []Node{{Name: "S", ID: 1}, {Name: "T", ID: 2}}, "S", "T", "ATLAS", 3)
	if err == nil || p != nil {
		t.Fatal("unreachable destination accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Build(ctx, exampleNodes(), "Router-21", "Router-28", "ATLAS", 3); err == nil {
		t.Fatal("cancelled planning accepted")
	}
}
