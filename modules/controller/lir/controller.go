// Package lir 为小规模星座安装单位跳数的 LiR 路径，所有网络操作均受上下文取消控制。
package lir

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"sort"
	"sync/atomic"
	"time"

	routing "zhanghefan123/security_topology/modules/controller"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// Interface extends the existing wire configuration with the live Linux index.
// The entity's Ifidx is a naming counter and must not be used here.
type Interface struct {
	nodeconfig.Interface
	Index int `json:"ifindex"`
}
type Plan struct {
	Interfaces []Interface        `json:"interfaces"`
	Routes     []nodeconfig.Route `json:"routes"`
}
type device struct {
	Index int  `json:"ifindex"`
	MTU   int  `json:"mtu"`
	Up    bool `json:"up"`
}
type inspection struct {
	Stale       int               `json:"stale"`
	Version     uint32            `json:"version"`
	Epoch       uint32            `json:"epoch"`
	RequiredMTU int               `json:"required_mtu"`
	Interfaces  map[string]device `json:"interfaces"`
}
type edge struct{ from, to, link int }
type Controller struct {
	Nodes    []routing.Node
	Snapshot func() []routing.Link
	Log      func(string)
	// Endpoints are the business sources/destinations. Transit nodes only need
	// destination routes when partial encoding can require re-encoding there.
	Endpoints map[int]bool
	Reencode  bool
	revision  atomic.Uint64
	version   uint32
	applied   map[int]uint32
	installed map[int]Plan
	client    *http.Client
	last      map[int]Plan
	linkIDs   map[string]int
	nextLink  int
	healthy   bool
}

func (c *Controller) Notify() { c.revision.Add(1) }

func (c *Controller) post(ctx context.Context, n routing.Node, data any, result any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("http://127.0.0.1:%d/lirControl", n.ControlPort), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", n.Name, err)
	}
	defer resp.Body.Close()
	var reply struct {
		Status  string          `json:"status"`
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&reply); err != nil {
		return err
	}
	if resp.StatusCode != 200 || reply.Status != "success" {
		return fmt.Errorf("%s: %s", n.Name, reply.Message)
	}
	if result != nil {
		return json.Unmarshal(reply.Result, result)
	}
	return nil
}

func (c *Controller) Run(ctx context.Context) {
	c.client = &http.Client{Transport: &http.Transport{Proxy: nil}}
	defer c.client.CloseIdleConnections()
	c.linkIDs = map[string]int{}
	c.last = map[int]Plan{}
	c.applied = map[int]uint32{}
	c.installed = map[int]Plan{}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if err := c.reconcile(ctx); err != nil && ctx.Err() == nil && c.Log != nil {
			c.Log(err.Error())
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *Controller) plans(states map[string]inspection) (map[int]Plan, map[int]bool, error) {
	byName := map[string]routing.Node{}
	edges := []edge{}
	available := map[int]bool{}
	plans := map[int]Plan{}
	for _, n := range c.Nodes {
		byName[n.Name] = n
		plans[n.GraphNodeID] = Plan{Interfaces: []Interface{}, Routes: []nodeconfig.Route{}}
	}
	links := c.Snapshot()
	sort.Slice(links, func(i, j int) bool { return fmt.Sprint(links[i]) < fmt.Sprint(links[j]) })
	for _, l := range links {
		a, aok := byName[l.A]
		b, bok := byName[l.B]
		ai, aiok := states[l.A].Interfaces[l.AInterface]
		bi, biok := states[l.B].Interfaces[l.BInterface]
		if !aok || !bok || !aiok || !biok || !ai.Up || !bi.Up || ai.MTU < states[l.A].RequiredMTU || bi.MTU < states[l.B].RequiredMTU {
			continue
		}
		aIP, _, aErr := net.ParseCIDR(l.AIPv4)
		bIP, _, bErr := net.ParseCIDR(l.BIPv4)
		if aErr != nil || bErr != nil || aIP.To4() == nil || bIP.To4() == nil {
			continue
		}
		add := func(from, to routing.Node, name, peer string, index, otherIndex int) error {
			// 接口重建后即便名字相同也分配新标识，旧包不会因标识复用被导向新连接。
			key := fmt.Sprintf("%d/%d/%s/%d/%d", from.GraphNodeID, to.GraphNodeID, name, index, otherIndex)
			id := c.linkIDs[key]
			if id == 0 {
				c.nextLink++
				if c.nextLink > 2147483647 {
					return fmt.Errorf("LiR link ID exhausted")
				}
				id = c.nextLink
				c.linkIDs[key] = id
			}
			available[id] = true
			p := plans[from.GraphNodeID]
			p.Interfaces = append(p.Interfaces, Interface{Interface: nodeconfig.Interface{Name: name, LinkID: id, SourceNodeID: from.GraphNodeID, TargetNodeID: to.GraphNodeID, PeerIPv4: peer}, Index: index})
			plans[from.GraphNodeID] = p
			edges = append(edges, edge{from.GraphNodeID, to.GraphNodeID, id})
			return nil
		}
		if err := add(a, b, l.AInterface, bIP.String(), ai.Index, bi.Index); err != nil {
			return nil, nil, err
		}
		if err := add(b, a, l.BInterface, aIP.String(), bi.Index, ai.Index); err != nil {
			return nil, nil, err
		}
	}
	adj := routing.Adjacency(edges, func(e edge) int { return e.from }, func(a, b edge) bool {
		if a.to != b.to {
			return a.to < b.to
		}
		return a.link < b.link
	})
	for _, source := range c.Nodes {
		if !c.Endpoints[source.GraphNodeID] && !c.Reencode {
			continue
		}
		paths := map[int]nodeconfig.Route{}
		for dest, path := range routing.ShortestPaths(source.GraphNodeID, adj, func(e edge) int { return e.to }, 64) {
			route := nodeconfig.Route{Source: source.GraphNodeID, Destination: dest, LinkIDs: []int{}, NodeIDs: []int{}}
			for _, e := range path {
				route.LinkIDs = append(route.LinkIDs, e.link)
				route.NodeIDs = append(route.NodeIDs, e.to)
			}
			paths[dest] = route
		}
		for _, old := range c.last[source.GraphNodeID].Routes {
			if best, ok := paths[old.Destination]; ok && len(best.LinkIDs) == len(old.LinkIDs) && pathAvailable(old, available) {
				paths[old.Destination] = old
			}
		}
		p := plans[source.GraphNodeID]
		for _, target := range c.Nodes {
			if c.Endpoints[target.GraphNodeID] && target.GraphNodeID != source.GraphNodeID {
				if r, ok := paths[target.GraphNodeID]; ok {
					p.Routes = append(p.Routes, r)
				}
			}
		}
		sort.Slice(p.Routes, func(i, j int) bool { return p.Routes[i].Destination < p.Routes[j].Destination })
		plans[source.GraphNodeID] = p
	}
	return plans, available, nil
}

func pathAvailable(r nodeconfig.Route, available map[int]bool) bool {
	for _, link := range r.LinkIDs {
		if !available[link] {
			return false
		}
	}
	return true
}
func routeMap(p Plan) map[int]nodeconfig.Route {
	result := map[int]nodeconfig.Route{}
	for _, r := range p.Routes {
		result[r.Destination] = r
	}
	return result
}

func (c *Controller) gate(ctx context.Context, n routing.Node, destinations []int, blocked bool) error {
	if len(destinations) == 0 {
		return nil
	}
	return c.post(ctx, n, map[string]any{"action": "gate", "version": c.version, "destinations": destinations, "blocked": blocked}, nil)
}

func (c *Controller) reconcile(ctx context.Context) (err error) {
	revision := c.revision.Load()
	states := map[string]inspection{}
	for _, n := range c.Nodes {
		var state inspection
		if err = c.post(ctx, n, map[string]any{"action": "inspect"}, &state); err != nil {
			return err
		}
		states[n.Name] = state
		if state.Stale > 0 || state.Version != c.applied[n.GraphNodeID] {
			c.healthy = false
		}
		if state.Epoch > c.version {
			c.version = state.Epoch
		}
	}
	plans, available, err := c.plans(states)
	if err != nil {
		return err
	}
	if c.healthy && reflect.DeepEqual(plans, c.last) {
		return nil
	}
	if c.version == ^uint32(0) {
		return fmt.Errorf("LiR control version exhausted")
	}
	c.version++
	changed := map[int][]int{}
	invalid := map[int][]int{}
	for _, n := range c.Nodes {
		if !c.Endpoints[n.GraphNodeID] {
			continue
		}
		old, next := routeMap(c.last[n.GraphNodeID]), routeMap(plans[n.GraphNodeID])
		for _, target := range c.Nodes {
			if !c.Endpoints[target.GraphNodeID] || target.GraphNodeID == n.GraphNodeID {
				continue
			}
			a, aok := old[target.GraphNodeID]
			b, bok := next[target.GraphNodeID]
			if !c.healthy || aok != bok || !reflect.DeepEqual(a, b) {
				changed[n.GraphNodeID] = append(changed[n.GraphNodeID], target.GraphNodeID)
			}
			if aok && !pathAvailable(a, available) {
				invalid[n.GraphNodeID] = append(invalid[n.GraphNodeID], target.GraphNodeID)
			}
		}
	}
	// Keep per-node installed plans/versions: unchanged satellites retain their
	// snapshots, and partial commits can be reconciled after a later failure.
	updates := []routing.Node{}
	for _, endpoint := range []bool{false, true} {
		for _, n := range c.Nodes {
			if c.Endpoints[n.GraphNodeID] != endpoint {
				continue
			}
			id, state := n.GraphNodeID, states[n.Name]
			previous, known := c.installed[id]
			if !known || state.Stale > 0 || state.Version != c.applied[id] ||
				!reflect.DeepEqual(previous, plans[id]) || len(changed[id]) > 0 {
				updates = append(updates, n)
			}
		}
	}
	c.healthy = false
	// 失败后保持受影响源端关闭。即使有部分节点已提交，也不恢复不完整的新路径。
	defer func() {
		if err != nil {
			for _, n := range c.Nodes {
				if e := c.gate(ctx, n, changed[n.GraphNodeID], true); e != nil && c.Log != nil {
					c.Log("gate failure: " + e.Error())
				}
			}
		}
	}()
	for _, n := range c.Nodes {
		if err = c.gate(ctx, n, invalid[n.GraphNodeID], true); err != nil {
			return err
		}
	}
	for _, n := range updates {
		p := plans[n.GraphNodeID]
		if err = c.post(ctx, n, map[string]any{"action": "stage", "version": c.version, "interfaces": p.Interfaces, "routes": p.Routes}, nil); err != nil {
			return err
		}
		if revision != c.revision.Load() {
			return fmt.Errorf("topology changed during LiR staging; retry")
		}
	}
	for _, n := range c.Nodes {
		if err = c.gate(ctx, n, changed[n.GraphNodeID], true); err != nil {
			return err
		}
	}
	// Prepare transit forwarding before installing endpoint source paths.
	// All affected sources remain gated until every required commit succeeds.
	for _, n := range updates {
		if revision != c.revision.Load() {
			return fmt.Errorf("topology changed during LiR commit; retry")
		}
		if err = c.post(ctx, n, map[string]any{"action": "commit", "version": c.version}, nil); err != nil {
			return err
		}
		c.applied[n.GraphNodeID] = c.version
		c.installed[n.GraphNodeID] = plans[n.GraphNodeID]
	}
	for _, n := range c.Nodes {
		if revision != c.revision.Load() {
			return fmt.Errorf("topology changed before LiR release; retry")
		}
		ready := []int{}
		next := routeMap(plans[n.GraphNodeID])
		for _, dest := range changed[n.GraphNodeID] {
			if _, ok := next[dest]; ok {
				ready = append(ready, dest)
			}
		}
		if err = c.gate(ctx, n, ready, false); err != nil {
			return err
		}
	}
	if revision != c.revision.Load() {
		return fmt.Errorf("topology changed during LiR release; retry")
	}
	for _, n := range c.Nodes {
		next := routeMap(plans[n.GraphNodeID])
		for _, dest := range changed[n.GraphNodeID] {
			if c.Log != nil {
				r, ok := next[dest]
				c.Log(fmt.Sprintf("version=%d source=%s destination=%d reachable=%t hops=%d links=%v", c.version, n.Name, dest, ok, len(r.LinkIDs), r.LinkIDs))
			}
		}
	}
	c.last = plans
	c.healthy = true
	if c.Log != nil {
		c.Log(fmt.Sprintf("LiR version %d installed: updated %d/%d nodes, %d directed links, cost=1 per hop", c.version, len(updates), len(c.Nodes), len(available)))
	}
	return nil
}
