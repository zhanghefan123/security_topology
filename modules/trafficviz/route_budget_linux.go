package trafficviz

import (
	"context"
	"fmt"
	"net"
	"net/netip"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netlink/nl"
	"golang.org/x/sys/unix"
)

type routeBudget struct {
	mtu, segments int
}

func (b routeBudget) innerMTU() int {
	if b.segments == 0 {
		return b.mtu
	}
	// Keep the same one-slot reserve as the node transport's MSS calculation.
	return b.mtu - 48 - 16*(b.segments+1)
}

func (b routeBudget) validate(r Request) error {
	if b.mtu < 1280 || b.mtu > 65535 {
		return fmt.Errorf("业务链路 MTU %d 不在支持范围 1280–65535 内", b.mtu)
	}
	if b.segments > 127 {
		return fmt.Errorf("实际 SRv6 路由包含 %d 个 SID，超过支持上限 127", b.segments)
	}
	if b.innerMTU()-60 < 64 {
		return fmt.Errorf("实际路径 MTU 不足：链路 MTU %d，双向最大 SID 数 %d，可用内层 MTU %d", b.mtu, b.segments, b.innerMTU())
	}
	if r.Transport == "UDP" && r.PayloadSize > b.innerMTU()-48 {
		return fmt.Errorf("当前路径的 UDP 报文大小上限为 %d 字节（链路 MTU %d，双向最大 SID 数 %d），当前为 %d 字节", b.innerMTU()-48, b.mtu, b.segments, r.PayloadSize)
	}
	return nil
}

// Read the installed FIB policy, not a graph path or the constellation's node
// count. FIBMatch preserves the encapsulation attributes of the matched route.
// Both ends matter: TCP ACKs/completion reports also use the reverse policy.
func installedSIDCount(h *netlink.Handle, source, destination netip.Addr, business map[int]bool) (int, error) {
	routes, err := h.RouteGetWithOptions(net.IP(destination.AsSlice()), &netlink.RouteGetOptions{
		SrcAddr: net.IP(source.AsSlice()), FIBMatch: true,
	})
	if err != nil {
		return 0, fmt.Errorf("读取实际 SRv6 路由失败: %w", err)
	}
	if len(routes) != 1 || routes[0].Type != unix.RTN_UNICAST {
		return 0, fmt.Errorf("没有唯一的 SRv6 单播路由")
	}
	route := routes[0]
	if len(route.MultiPath) != 0 {
		return 0, fmt.Errorf("暂不支持多下一跳 SRv6 策略的 MTU 检查")
	}
	if !business[route.LinkIndex] {
		return 0, fmt.Errorf("SRv6 路由出口不是当前有效业务链路，可能正在切换")
	}
	encap, ok := route.Encap.(*netlink.SEG6Encap)
	if !ok || encap == nil || encap.Mode != nl.SEG6_IPTUN_MODE_ENCAP || len(encap.Segments) == 0 {
		return 0, fmt.Errorf("实际路由缺少受支持的 SRv6 encap SID 列表")
	}
	for _, sid := range encap.Segments {
		if sid.To4() != nil || sid.To16() == nil {
			return 0, fmt.Errorf("实际 SRv6 路由包含无效 IPv6 SID")
		}
	}
	return len(encap.Segments), nil
}

func (c *capture) readRouteBudget(ctx context.Context, source, target Node, src, dst netip.Addr, srv6 bool, links []Link) (routeBudget, error) {
	b := routeBudget{mtu: 65535}
	business := map[string]map[string]bool{}
	for _, link := range links {
		for _, end := range []struct{ node, intf string }{{link.Source, link.SourceInterface}, {link.Target, link.TargetInterface}} {
			if business[end.node] == nil {
				business[end.node] = map[string]bool{}
			}
			business[end.node][end.intf] = true
		}
	}
	found, endpoints := false, 0
	for _, n := range c.nodes {
		if err := ctx.Err(); err != nil {
			return b, err
		}
		if len(business[n.node.Name]) == 0 {
			continue
		}
		interfaces, err := n.handle.LinkList()
		if err != nil {
			return b, fmt.Errorf("%s: 无法读取业务接口 MTU: %w", n.node.Name, err)
		}
		indices := map[int]bool{}
		for _, intf := range interfaces {
			a := intf.Attrs()
			if !business[n.node.Name][a.Name] {
				continue
			}
			if a.MTU <= 0 {
				return b, fmt.Errorf("%s/%s: 无效 MTU %d", n.node.Name, a.Name, a.MTU)
			}
			indices[a.Index] = true
			found = true
			if a.MTU < b.mtu {
				b.mtu = a.MTU
			}
		}
		if len(indices) != len(business[n.node.Name]) {
			return b, fmt.Errorf("%s: 业务接口正在切换，无法确认 MTU", n.node.Name)
		}
		if srv6 && (n.node.Name == source.Name || n.node.Name == target.Name) {
			from, to := src, dst
			if n.node.Name == target.Name {
				from, to = dst, src
			}
			segments, err := installedSIDCount(n.handle, from, to, indices)
			if err != nil {
				return b, fmt.Errorf("%s: %w", n.node.Name, err)
			}
			endpoints++
			if segments > b.segments {
				b.segments = segments
			}
		}
	}
	if !found || (srv6 && endpoints != 2) {
		return b, fmt.Errorf("缺少当前业务链路或地面站 SRv6 路由，无法确认 MTU")
	}
	return b, nil
}
