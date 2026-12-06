package link

import (
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
	"golang.org/x/sys/unix"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/intf"
)

// OperationalState retains static routes flushed by an administrative down.
// Owned by one topology update worker; the veth and ifindices remain stable.
type OperationalState struct {
	saved  [2]bool
	routes [2][]netlink.Route
}

// Set changes both endpoints through namespace-bound Netlink sockets. No docker
// exec, shell, or ip subprocess is used. Dynamic routing protocols own their own
// recovery; only boot/static routes and configured interface addresses are saved.
func (s *OperationalState) Set(l *AbstractLink, up bool) error {
	source, err := l.SourceNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return err
	}
	target, err := l.TargetNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return err
	}
	set := func(endpoint, pid int, iface *intf.NetworkInterface, enabled bool) error {
		name := iface.IfName
		if pid <= 0 {
			return fmt.Errorf("invalid namespace PID for %s", name)
		}
		ns, err := netns.GetFromPid(pid)
		if err != nil {
			return err
		}
		defer ns.Close()
		h, err := netlink.NewHandleAt(ns, unix.NETLINK_ROUTE)
		if err != nil {
			return err
		}
		defer h.Close()
		if err := h.SetSocketTimeout(2 * time.Second); err != nil {
			return err
		}
		dev, err := h.LinkByName(name)
		if err != nil {
			return fmt.Errorf("find %s: %w", name, err)
		}
		if enabled {
			if err := h.LinkSetUp(dev); err != nil {
				return err
			}
			for _, value := range []string{iface.SourceIpv4Addr, iface.SourceIpv6Addr} {
				address, err := netlink.ParseAddr(value)
				if err != nil {
					return err
				}
				if address.IP.To4() == nil {
					address.Flags |= unix.IFA_F_NODAD
				}
				if err := h.AddrReplace(dev, address); err != nil {
					return err
				}
			}
			for _, route := range s.routes[endpoint] {
				if route.LinkIndex != dev.Attrs().Index {
					return fmt.Errorf("interface %s recreated during ISL outage", name)
				}
				if err := h.RouteReplace(&route); err != nil {
					return err
				}
			}
			return nil
		}
		if !s.saved[endpoint] && dev.Attrs().Flags&net.FlagUp != 0 {
			routes, err := h.RouteList(dev, netlink.FAMILY_ALL)
			if err != nil {
				return err
			}
			for _, route := range routes {
				// The central controller uses protocol 196, FRR uses its own
				// protocols. Never resurrect their obsolete routes on recovery.
				if route.Protocol == unix.RTPROT_STATIC || route.Protocol == unix.RTPROT_BOOT {
					route.Flags &= unix.RTNH_F_ONLINK
					s.routes[endpoint] = append(s.routes[endpoint], route)
				}
			}
			s.saved[endpoint] = true
		}
		return h.LinkSetDown(dev)
	}
	// Attempt both endpoints even if one fails. A partially restored pair must
	// stay out of the routing graph and is brought down before the next retry.
	err = errors.Join(set(0, source.Pid, l.SourceInterface, up), set(1, target.Pid, l.TargetInterface, up))
	if up && err != nil {
		err = errors.Join(err, set(0, source.Pid, l.SourceInterface, false), set(1, target.Pid, l.TargetInterface, false))
	}
	if up && err == nil {
		*s = OperationalState{}
	}
	return err
}
