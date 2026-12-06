package srv6

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"time"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netlink/nl"
	"github.com/vishvananda/netns"
	"golang.org/x/sys/unix"
)

const routeProtocol = 196

// routeTable belongs to one node worker. All operations, including Close, must
// be serialized by that worker (or called after the worker has stopped).
// The socket remains in the target netns; route writes never run setns or exec.
type routeTable struct {
	handle      *netlink.Handle
	pid         int
	namespace   unix.Stat_t
	applied     map[routeKey]netlink.Route
	lastRefresh time.Time
}

type routeKey struct {
	destination string
	table       int
	priority    int
}

func keyForRoute(route netlink.Route) routeKey {
	return routeKey{route.Dst.String(), route.Table, route.Priority}
}

func openRouteTable(pid int) (*routeTable, error) {
	if pid <= 0 {
		return nil, fmt.Errorf("invalid container PID %d", pid)
	}
	ns, err := netns.GetFromPid(pid)
	if err != nil {
		return nil, fmt.Errorf("open netns for PID %d: %w", pid, err)
	}
	defer ns.Close()
	var identity unix.Stat_t
	if err := unix.Fstat(int(ns), &identity); err != nil {
		return nil, err
	}
	handle, err := netlink.NewHandleAt(ns, unix.NETLINK_ROUTE)
	if err != nil {
		return nil, fmt.Errorf("open route socket for PID %d: %w", pid, err)
	}
	if err := handle.SetSocketTimeout(2 * time.Second); err != nil {
		handle.Close()
		return nil, err
	}
	return &routeTable{handle: handle, pid: pid, namespace: identity, applied: map[routeKey]netlink.Route{}}, nil
}

// A socket pins its old namespace even after the container exits. Check the
// process namespace before reusing it, including PID reuse with another netns.
func (t *routeTable) current() bool {
	var identity unix.Stat_t
	return unix.Stat(fmt.Sprintf("/proc/%d/ns/net", t.pid), &identity) == nil &&
		identity.Dev == t.namespace.Dev && identity.Ino == t.namespace.Ino
}

func (t *routeTable) Close() {
	t.handle.Close()
}

// Refresh only our protocol's routes, infrequently, to repair external deletion
// without dumping a route table for every write. A failed dump never replaces
// the cache with a partial snapshot.
func (t *routeTable) refresh() error {
	if !t.lastRefresh.IsZero() && time.Since(t.lastRefresh) < 30*time.Second {
		return nil
	}
	routes, err := t.handle.RouteListFiltered(netlink.FAMILY_V6,
		&netlink.Route{Table: unix.RT_TABLE_MAIN, Protocol: routeProtocol},
		netlink.RT_FILTER_TABLE|netlink.RT_FILTER_PROTOCOL)
	if err != nil {
		return fmt.Errorf("read managed routes: %w", err)
	}
	applied := make(map[routeKey]netlink.Route, len(routes))
	for _, route := range routes {
		if route.Dst != nil {
			applied[keyForRoute(route)] = route
		}
	}
	t.applied = applied
	t.lastRefresh = time.Now()
	return nil
}

// Apply accepts desired routes for this controller, but sends only differences.
// A successful ACK commits exactly one cache entry; other failures
// do not cause successful writes to be repeated. This is not a kernel transaction.
func (t *routeTable) Apply(ctx context.Context, desired []netlink.Route, prune bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	wanted := make(map[routeKey]netlink.Route, len(desired))
	for _, route := range desired {
		if route.Dst == nil || route.Protocol != routeProtocol || route.Table != unix.RT_TABLE_MAIN {
			return fmt.Errorf("route outside managed SRv6 table: %v", route)
		}
		key := keyForRoute(route)
		if _, duplicate := wanted[key]; duplicate {
			return fmt.Errorf("duplicate desired route: %v", key)
		}
		wanted[key] = route
	}
	if err := t.refresh(); err != nil {
		return err
	}
	var failures []error
	// Preserve caller order: local SIDs can be installed before ingress policies.
	for _, route := range desired {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		key := keyForRoute(route)
		if previous, exists := t.applied[key]; exists && sameRoute(previous, route) {
			continue
		}
		if err := t.handle.RouteReplace(&route); err != nil {
			// An ACK timeout does not prove the kernel rejected the write. Read
			// back next round before trusting the old cache or a changed policy.
			t.lastRefresh = time.Time{}
			failures = append(failures, fmt.Errorf("replace %s: %w", key.destination, err))
			continue
		}
		t.applied[key] = route
	}
	// Keep old dependencies until all new/updated routes have been acknowledged.
	if len(failures) != 0 {
		return errors.Join(failures...)
	}
	if !prune {
		return nil
	}
	var stale []routeKey
	for key := range t.applied {
		if _, keep := wanted[key]; !keep {
			stale = append(stale, key)
		}
	}
	sort.Slice(stale, func(i, j int) bool {
		if stale[i].destination != stale[j].destination {
			return stale[i].destination < stale[j].destination
		}
		return stale[i].priority < stale[j].priority
	})
	for _, key := range stale {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		route := t.applied[key]
		if err := t.handle.RouteDel(&route); err != nil && !errors.Is(err, unix.ESRCH) && !errors.Is(err, unix.ENOENT) && !errors.Is(err, unix.ENODEV) {
			t.lastRefresh = time.Time{}
			failures = append(failures, fmt.Errorf("delete %s: %w", key.destination, err))
			continue
		}
		delete(t.applied, key)
	}
	return errors.Join(failures...)
}

func sameRoute(actual, desired netlink.Route) bool {
	// Kernel link state flags are observations, not configured route attributes.
	actual.Flags &= unix.RTNH_F_ONLINK
	desired.Flags &= unix.RTNH_F_ONLINK
	// Linux reports an implicit loopback device for an unreachable route.
	if actual.Type == unix.RTN_UNREACHABLE && desired.Type == unix.RTN_UNREACHABLE {
		actual.LinkIndex, desired.LinkIndex = 0, 0
	}
	return actual.Equal(desired)
}

func ipv6Address(value string) (net.IP, error) {
	ip := net.ParseIP(value)
	if ip == nil || ip.To4() != nil {
		return nil, fmt.Errorf("invalid IPv6 address %q", value)
	}
	return ip.To16(), nil
}

func managedRoute(address string, priority int) (netlink.Route, error) {
	ip, err := ipv6Address(address)
	if err != nil {
		return netlink.Route{}, err
	}
	return netlink.Route{
		Dst:    &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)},
		Family: netlink.FAMILY_V6, Table: unix.RT_TABLE_MAIN,
		Protocol: routeProtocol, Priority: priority, Type: unix.RTN_UNICAST,
		Scope: netlink.SCOPE_UNIVERSE,
	}, nil
}

func localSIDRoute(n *nodeState) (netlink.Route, error) {
	route, err := managedRoute(n.Config.LocalSID, 1024)
	if err != nil {
		return route, err
	}
	link, err := n.routes.handle.LinkByName(interfaceName)
	if err != nil {
		return route, err
	}
	encap := &netlink.SEG6LocalEncap{Action: nl.SEG6_LOCAL_ACTION_END_DT6, Table: unix.RT_TABLE_LOCAL}
	encap.Flags[nl.SEG6_LOCAL_ACTION] = true
	encap.Flags[nl.SEG6_LOCAL_TABLE] = true
	route.LinkIndex, route.Encap = link.Attrs().Index, encap
	return route, nil
}
