package srv6

import (
	"fmt"
	"net"
	"sort"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netlink/nl"
	"golang.org/x/sys/unix"
	routing "zhanghefan123/security_topology/modules/controller"
)

type edge struct {
	key, from, to, device      string
	index                      int
	sid, localPeer, remotePeer string
}

type nodePlan struct {
	dependencies []netlink.Route
	ingress      []netlink.Route
	addresses    map[addressKey]struct{}
}

func (p *nodePlan) all() []netlink.Route {
	return append(append([]netlink.Route{}, p.dependencies...), p.ingress...)
}

func (c *Controller) adjacency(key, from, to, device string, index int) (edge, error) {
	if old, exists := c.edges[key]; exists {
		return old, nil
	}
	if c.nextSID == ^uint32(0) {
		return edge{}, fmt.Errorf("SRv6 adjacency ID space exhausted")
	}
	c.nextSID++
	address := func(prefix uint16) string {
		value := fmt.Sprintf("fd00:%x:%x:%x:%x:%x:%x:%x", prefix,
			uint16(c.boot>>48), uint16(c.boot>>32), uint16(c.boot>>16), uint16(c.boot),
			uint16(c.nextSID>>16), uint16(c.nextSID))
		return net.ParseIP(value).String()
	}
	return edge{key: key, from: from, to: to, device: device, index: index,
		sid: address(0x5e8), localPeer: address(0x5e9)}, nil
}

// Unit-cost BFS provides deterministic minimum-hop paths. For removals, only
// sources whose installed path tree used the removed edge are recomputed.
// Additions can improve an unrelated path, so they recompute all sources.
func (c *Controller) compute(links []routing.Link) (bool, int, error) {
	next := map[string]edge{}
	for _, link := range links {
		a, aOK := c.byName[link.A]
		b, bOK := c.byName[link.B]
		if !aOK || !bOK || !a.prepared || !b.prepared {
			continue
		}
		ai, bi := a.interfaces[link.AInterface], b.interfaces[link.BInterface]
		if !ai.up || !bi.up {
			continue
		}
		key := fmt.Sprintf("%s/%d/%s/%d>%s/%d/%s/%d", a.Name, a.generation, link.AInterface, ai.index, b.Name, b.generation, link.BInterface, bi.index)
		reverse := fmt.Sprintf("%s/%d/%s/%d>%s/%d/%s/%d", b.Name, b.generation, link.BInterface, bi.index, a.Name, a.generation, link.AInterface, ai.index)
		ab, err := c.adjacency(key, a.Name, b.Name, link.AInterface, ai.index)
		if err != nil {
			return false, 0, err
		}
		ba, err := c.adjacency(reverse, b.Name, a.Name, link.BInterface, bi.index)
		if err != nil {
			return false, 0, err
		}
		ab.remotePeer, ba.remotePeer = ba.localPeer, ab.localPeer
		next[key], next[reverse] = ab, ba
	}
	dirty := map[string]bool{}
	changed, added := false, len(c.paths) == 0
	for key := range next {
		if _, exists := c.edges[key]; !exists {
			changed, added = true, true
		}
	}
	for key := range c.edges {
		if _, exists := next[key]; !exists {
			changed = true
			for source := range c.users[key] {
				dirty[source] = true
			}
		}
	}
	if added {
		for _, n := range c.states {
			dirty[n.Name] = true
		}
	}
	c.edges = next
	edges := make([]edge, 0, len(next))
	for _, e := range next {
		edges = append(edges, e)
	}
	adj := routing.Adjacency(edges, func(e edge) string { return e.from }, func(a, b edge) bool {
		if a.to != b.to {
			return a.to < b.to
		}
		return a.key < b.key
	})
	for source := range dirty {
		c.paths[source] = routing.ShortestPaths(source, adj, func(e edge) string { return e.to }, 0)
	}
	if changed || added {
		c.users = map[string]map[string]bool{}
		for source, paths := range c.paths {
			for _, path := range paths {
				for _, e := range path {
					if c.users[e.key] == nil {
						c.users[e.key] = map[string]bool{}
					}
					c.users[e.key][source] = true
				}
			}
		}
	}
	return changed || added, len(dirty), nil
}

func guardRoutes() []netlink.Route {
	var routes []netlink.Route
	for _, prefix := range []string{"fd00:5e6::/32", "fd00:5e7::/32", "fd00:5e8::/32", "fd00:5e9::/32"} {
		_, destination, _ := net.ParseCIDR(prefix)
		routes = append(routes, netlink.Route{Dst: destination, Table: unix.RT_TABLE_MAIN,
			Protocol: routeProtocol, Priority: 32760, Type: unix.RTN_UNREACHABLE, Family: netlink.FAMILY_V6})
	}
	return routes
}

func peerRoute(address string, e edge) (netlink.Route, error) {
	route, err := managedRoute(address, 10)
	if err != nil {
		return route, err
	}
	route.Gw, err = ipv6Address(e.remotePeer)
	route.LinkIndex, route.Flags = e.index, unix.RTNH_F_ONLINK
	return route, err
}

func (c *Controller) makePlans() (map[string]*nodePlan, error) {
	plans := map[string]*nodePlan{}
	for _, n := range c.states {
		p := &nodePlan{dependencies: guardRoutes(), addresses: map[addressKey]struct{}{}}
		if n.prepared {
			p.dependencies = append(p.dependencies, n.localRoute)
		}
		plans[n.Name] = p
	}
	keys := make([]string, 0, len(c.edges))
	for key := range c.edges {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		e := c.edges[key]
		p := plans[e.from]
		p.addresses[addressKey{e.index, e.localPeer}] = struct{}{}
		peer, err := peerRoute(e.remotePeer, e)
		if err != nil {
			return nil, err
		}
		local, err := managedRoute(e.sid, 10)
		if err != nil {
			return nil, err
		}
		nh, err := ipv6Address(e.remotePeer)
		if err != nil {
			return nil, err
		}
		encap := &netlink.SEG6LocalEncap{Action: nl.SEG6_LOCAL_ACTION_END_X, In6Addr: nh}
		encap.Flags[nl.SEG6_LOCAL_ACTION], encap.Flags[nl.SEG6_LOCAL_NH6] = true, true
		local.Encap, local.LinkIndex = encap, e.index
		p.dependencies = append(p.dependencies, peer, local)
	}
	for _, source := range c.states {
		p := plans[source.Name]
		firstSIDRoutes := map[routeKey]netlink.Route{}
		for _, target := range c.states {
			if target.Name == source.Name {
				continue
			}
			route, err := managedRoute(target.Config.ServiceAddress, 10)
			if err != nil {
				return nil, err
			}
			path := c.paths[source.Name][target.Name]
			if len(path) == 0 {
				route.Type = unix.RTN_UNREACHABLE
				p.ingress = append(p.ingress, route)
				continue
			}
			// A->B->C->D: first hop is pinned to B; SRH is [B->C,
			// C->D, D:End.DT6]. Netlink expects the reverse wire order.
			segments := []net.IP{}
			for _, e := range path[1:] {
				ip, err := ipv6Address(e.sid)
				if err != nil {
					return nil, err
				}
				segments = append(segments, ip)
			}
			last, err := ipv6Address(target.Config.LocalSID)
			if err != nil {
				return nil, err
			}
			segments = append(segments, last)
			if len(segments) > 127 {
				return nil, fmt.Errorf("%s -> %s exceeds SRH segment capacity", source.Name, target.Name)
			}
			firstSID := segments[0].String()
			firstHopRoute, err := peerRoute(firstSID, path[0])
			if err != nil {
				return nil, err
			}
			key := keyForRoute(firstHopRoute)
			if previous, exists := firstSIDRoutes[key]; exists && !sameRoute(previous, firstHopRoute) {
				return nil, fmt.Errorf("conflicting first hop for SID %s on %s", firstSID, source.Name)
			}
			firstSIDRoutes[key] = firstHopRoute
			for i, j := 0, len(segments)-1; i < j; i, j = i+1, j-1 {
				segments[i], segments[j] = segments[j], segments[i]
			}
			route.Encap = &netlink.SEG6Encap{Mode: nl.SEG6_IPTUN_MODE_ENCAP, Segments: segments}
			route.Src, err = ipv6Address(source.Config.ServiceAddress)
			if err != nil {
				return nil, err
			}
			route.LinkIndex = path[0].index
			route.Gw, _ = ipv6Address(path[0].remotePeer)
			route.Flags = unix.RTNH_F_ONLINK
			p.ingress = append(p.ingress, route)
		}
		var firstKeys []routeKey
		for key := range firstSIDRoutes {
			firstKeys = append(firstKeys, key)
		}
		sort.Slice(firstKeys, func(i, j int) bool { return firstKeys[i].destination < firstKeys[j].destination })
		for _, key := range firstKeys {
			p.dependencies = append(p.dependencies, firstSIDRoutes[key])
		}
	}
	return plans, nil
}
