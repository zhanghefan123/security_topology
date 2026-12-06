package srv6

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
	"golang.org/x/sys/unix"
)

func (c *Controller) prepare(ctx context.Context, n *nodeState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if n.routes == nil || !n.routes.current() {
		c.closeNode(n)
		pid := n.PID
		if n.boundOnce || pid <= 0 {
			if c.ResolvePID == nil {
				return fmt.Errorf("%s: missing PID resolver", n.Name)
			}
			lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
			var err error
			pid, err = c.ResolvePID(lookup, n.Name)
			cancel()
			if err != nil {
				return err
			}
		}
		table, err := openRouteTable(pid)
		if err != nil {
			return err
		}
		n.routes, n.boundOnce = table, true
		n.generation++
		n.configured = map[string]int{}
		n.addresses = map[addressKey]struct{}{}
		n.lastAddressRefresh = time.Time{}
	}
	h := n.routes.handle
	link, err := h.LinkByName(interfaceName)
	if err != nil {
		var absent netlink.LinkNotFoundError
		if !errors.As(err, &absent) {
			return err
		}
		if err := h.LinkAdd(&netlink.Dummy{LinkAttrs: netlink.LinkAttrs{Name: interfaceName}}); err != nil {
			return err
		}
		link, err = h.LinkByName(interfaceName)
		if err != nil {
			return err
		}
	}
	if err := h.LinkSetUp(link); err != nil {
		return err
	}
	lo, err := h.LinkByName("lo")
	if err != nil {
		return err
	}
	for _, entry := range []struct {
		link    netlink.Link
		address string
	}{
		{link, n.Config.NodeAddress + "/128"}, {lo, n.Config.ServiceAddress + "/128"},
	} {
		addr, err := netlink.ParseAddr(entry.address)
		if err != nil {
			return err
		}
		addr.Flags = unix.IFA_F_NODAD
		if err := h.AddrReplace(entry.link, addr); err != nil {
			return err
		}
	}
	if err := configureIPv6(n.routes.pid, []string{"all", "default", "lo", interfaceName}); err != nil {
		return err
	}
	n.localRoute, err = localSIDRoute(n)
	if err != nil {
		return err
	}
	desired := append(guardRoutes(), n.localRoute)
	for _, target := range c.Nodes {
		if target.Name == n.Name {
			continue
		}
		route, err := managedRoute(target.Config.ServiceAddress, 10)
		if err != nil {
			return err
		}
		route.Type = unix.RTN_UNREACHABLE
		desired = append(desired, route)
	}
	if err := n.routes.Apply(ctx, desired, true); err != nil {
		return err
	}
	n.prepared = true
	return nil
}

// setns is used only for sysctl setup on a new/recreated interface, never for
// route I/O. A dedicated goroutine owns the locked thread; if restoration fails,
// it exits while locked so the Go runtime discards that thread.
func configureIPv6(pid int, interfaces []string) error {
	ns, err := netns.GetFromPid(pid)
	if err != nil {
		return err
	}
	defer ns.Close()
	result := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		original, err := netns.Get()
		if err != nil {
			runtime.UnlockOSThread()
			result <- err
			return
		}
		defer original.Close()
		if err := netns.Set(ns); err != nil {
			runtime.UnlockOSThread()
			result <- err
			return
		}
		var failure error
		for _, name := range interfaces {
			for _, setting := range []string{"forwarding", "seg6_enabled", "ignore_routes_with_linkdown"} {
				path := "/proc/sys/net/ipv6/conf/" + name + "/" + setting
				if err := os.WriteFile(path, []byte("1\n"), 0); err != nil {
					failure = fmt.Errorf("%s: %w", path, err)
					break
				}
			}
			if failure != nil {
				break
			}
		}
		restore := netns.Set(original)
		if restore == nil {
			runtime.UnlockOSThread()
		}
		result <- errors.Join(failure, restore)
	}()
	return <-result
}

func (c *Controller) readInterfaces(n *nodeState) error {
	links, err := n.routes.handle.LinkList()
	if err != nil {
		return err
	}
	current := map[string]interfaceState{}
	var configure []string
	for _, link := range links {
		a := link.Attrs()
		if !strings.HasPrefix(a.Name, n.InterfacePrefix) {
			continue
		}
		current[a.Name] = interfaceState{a.Index, a.Flags&net.FlagUp != 0 && a.RawFlags&unix.IFF_LOWER_UP != 0}
		if n.configured[a.Name] != a.Index {
			configure = append(configure, a.Name)
		}
	}
	// Administrative down/up may flush IPv6 addresses and routes without
	// changing ifindex. Repair this node immediately rather than trusting the
	// previous ACK cache until the periodic 30-second refresh.
	changed := len(current) != len(n.interfaces)
	for name, state := range current {
		if old, exists := n.interfaces[name]; !exists || old != state {
			changed = true
			break
		}
	}
	if changed {
		n.lastAddressRefresh = time.Time{}
		n.routes.lastRefresh = time.Time{}
	}
	if len(configure) > 0 {
		if err := configureIPv6(n.routes.pid, configure); err != nil {
			return err
		}
	}
	for name := range n.configured {
		if _, exists := current[name]; !exists {
			delete(n.configured, name)
		}
	}
	for _, name := range configure {
		n.configured[name] = current[name].index
	}
	// Reconstruct owned addresses after rebinding, and occasionally repair
	// external address deletion. This also makes stale generation cleanup work
	// after a socket failure in a still-existing container namespace.
	if n.lastAddressRefresh.IsZero() || time.Since(n.lastAddressRefresh) >= 30*time.Second {
		addresses, err := n.routes.handle.AddrList(nil, netlink.FAMILY_V6)
		if err != nil {
			return err
		}
		_, prefix, _ := net.ParseCIDR("fd00:5e9::/32")
		actual := map[addressKey]struct{}{}
		for _, address := range addresses {
			if prefix.Contains(address.IP) {
				actual[addressKey{address.LinkIndex, address.IP.String()}] = struct{}{}
			}
		}
		n.addresses = actual
		n.lastAddressRefresh = time.Now()
	}
	n.interfaces = current
	return nil
}

func (c *Controller) watch(n *nodeState) error {
	if n.stopWatch != nil {
		n.stopWatch()
		n.stopWatch = nil
	}
	n.watchFailed.Store(false)
	ns, err := netns.GetFromPid(n.routes.pid)
	if err != nil {
		return err
	}
	defer ns.Close()
	ctx, cancel := context.WithCancel(context.Background())
	updates := make(chan netlink.LinkUpdate, 128)
	err = netlink.LinkSubscribeWithOptions(updates, ctx.Done(), netlink.LinkSubscribeOptions{
		Namespace: &ns,
		ErrorCallback: func(err error) {
			if ctx.Err() == nil {
				n.watchFailed.Store(true)
				c.Notify()
			}
		},
	})
	if err != nil {
		cancel()
		n.watchFailed.Store(true)
		return err
	}
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		known := map[string]interfaceState{}
		// Continue draining during cancellation: the library's producer sends
		// synchronously and closes this channel after its socket is closed.
		for update := range updates {
			if ctx.Err() != nil {
				continue
			}
			a := update.Link.Attrs()
			if !strings.HasPrefix(a.Name, n.InterfacePrefix) {
				continue
			}
			state := interfaceState{a.Index, a.Flags&net.FlagUp != 0 && a.RawFlags&unix.IFF_LOWER_UP != 0}
			old, seen := known[a.Name]
			if update.Header.Type == unix.RTM_DELLINK {
				delete(known, a.Name)
				c.Notify()
				continue
			}
			known[a.Name] = state
			if !seen || old != state {
				c.Notify()
			}
		}
		if ctx.Err() == nil {
			n.watchFailed.Store(true)
			c.Notify()
		}
	}()
	n.stopWatch = func() { cancel(); <-exited }
	// Close the gap between the previous snapshot and subscribing.
	c.Notify()
	return nil
}

func (c *Controller) installAddresses(n *nodeState, wanted map[addressKey]struct{}) error {
	for key := range wanted {
		if _, exists := n.addresses[key]; exists {
			continue
		}
		address, err := netlink.ParseAddr(key.address + "/128")
		if err != nil {
			return err
		}
		address.Flags = unix.IFA_F_NODAD
		link := &netlink.Dummy{LinkAttrs: netlink.LinkAttrs{Index: key.index}}
		if err := n.routes.handle.AddrReplace(link, address); err != nil {
			return err
		}
		n.addresses[key] = struct{}{}
	}
	return nil
}

func (c *Controller) removeAddresses(n *nodeState, wanted map[addressKey]struct{}) error {
	for key := range n.addresses {
		if _, keep := wanted[key]; keep {
			continue
		}
		address, err := netlink.ParseAddr(key.address + "/128")
		if err != nil {
			return err
		}
		link := &netlink.Dummy{LinkAttrs: netlink.LinkAttrs{Index: key.index}}
		err = n.routes.handle.AddrDel(link, address)
		if err != nil && !errors.Is(err, unix.ENODEV) && !errors.Is(err, unix.EADDRNOTAVAIL) && !errors.Is(err, unix.ENOENT) {
			return err
		}
		delete(n.addresses, key)
	}
	return nil
}
