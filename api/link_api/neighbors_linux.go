//go:build linux

package link_api

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"syscall"
	"time"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"

	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/services/http_server/params/services"
)

// SetPermanentIPv4Neighbors 在业务计时之前配置所有物理链路的双向邻居。
// 使用命名空间独立句柄，不发送探测包，不修改业务路由或运行中的实验计数。
func SetPermanentIPv4Neighbors(ctx context.Context, links []*link.AbstractLink, settings services.LinkSetupConfig) error {
	settings, err := settings.Normalized()
	if err != nil {
		return err
	}
	return runLinks(ctx, "static_ipv4_neighbors", links, settings.ParametersConcurrency, setLinkNeighbors)
}

type neighborEndpoint struct {
	handle *netlink.Handle
	device netlink.Link
	ip     net.IP
}

func openNeighborEndpoint(pid int, name, address string) (*neighborEndpoint, error) {
	if pid <= 0 || name == "" {
		return nil, fmt.Errorf("neighbor endpoint is not running: pid=%d interface=%q", pid, name)
	}
	ip, _, err := net.ParseCIDR(address)
	if err != nil || ip.To4() == nil {
		return nil, fmt.Errorf("invalid interface IPv4 CIDR %q", address)
	}
	ns, err := netns.GetFromPid(pid)
	if err != nil {
		return nil, fmt.Errorf("open namespace for pid %d: %w", pid, err)
	}
	defer ns.Close()
	h, err := netlink.NewHandleAt(ns, syscall.NETLINK_ROUTE)
	if err != nil {
		return nil, err
	}
	// 仅在成功时把句柄所有权交给调用方。
	ok := false
	defer func() {
		if !ok {
			h.Close()
		}
	}()
	if err := h.SetSocketTimeout(3 * time.Second); err != nil {
		return nil, err
	}
	dev, err := h.LinkByName(name)
	if err != nil {
		return nil, err
	}
	attrs := dev.Attrs()
	if attrs.Flags&net.FlagUp == 0 || len(attrs.HardwareAddr) != 6 ||
		attrs.HardwareAddr[0]&1 != 0 || bytes.Equal(attrs.HardwareAddr, make([]byte, 6)) {
		return nil, fmt.Errorf("interface %s is down or has an invalid Ethernet MAC", name)
	}
	addrs, err := h.AddrList(dev, netlink.FAMILY_V4)
	if err != nil {
		return nil, err
	}
	for _, addr := range addrs {
		if addr.IPNet != nil && addr.IP.Equal(ip) {
			ok = true
			return &neighborEndpoint{handle: h, device: dev, ip: ip.To4()}, nil
		}
	}
	return nil, fmt.Errorf("interface %s does not own configured IPv4 %s", name, ip)
}

func setLinkNeighbors(l *link.AbstractLink) error {
	if l.SourceNode == nil || l.TargetNode == nil {
		return fmt.Errorf("link endpoints are missing")
	}
	sourceNode, err := l.SourceNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return err
	}
	targetNode, err := l.TargetNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return err
	}
	source, err := openNeighborEndpoint(sourceNode.Pid, l.SourceInterface.IfName, l.SourceInterface.SourceIpv4Addr)
	if err != nil {
		return fmt.Errorf("source %s: %w", l.SourceContainerName, err)
	}
	defer source.handle.Close()
	target, err := openNeighborEndpoint(targetNode.Pid, l.TargetInterface.IfName, l.TargetInterface.SourceIpv4Addr)
	if err != nil {
		return fmt.Errorf("target %s: %w", l.TargetContainerName, err)
	}
	defer target.handle.Close()
	// 同时核对内核接口表将使用的 peer IP，避免给错误的下一跳建立映射。
	sourcePeer, _, sourceErr := net.ParseCIDR(l.SourceInterface.TargetIpv4Addr)
	targetPeer, _, targetErr := net.ParseCIDR(l.TargetInterface.TargetIpv4Addr)
	if sourceErr != nil || targetErr != nil || !sourcePeer.Equal(target.ip) || !targetPeer.Equal(source.ip) {
		return fmt.Errorf("link peer IPv4 addresses do not match opposite endpoints")
	}
	if err := source.installNeighbor(target); err != nil {
		return fmt.Errorf("%s -> %s: %w", l.SourceContainerName, l.TargetContainerName, err)
	}
	if err := target.installNeighbor(source); err != nil {
		return fmt.Errorf("%s -> %s: %w", l.TargetContainerName, l.SourceContainerName, err)
	}
	return nil
}

func (local *neighborEndpoint) installNeighbor(peer *neighborEndpoint) error {
	want := netlink.Neigh{LinkIndex: local.device.Attrs().Index, Family: netlink.FAMILY_V4,
		IP: peer.ip, HardwareAddr: peer.device.Attrs().HardwareAddr, State: netlink.NUD_PERMANENT}
	// NeighSet 对同一接口/IP 执行 replace；重试不会叠加条目。
	if err := local.handle.NeighSet(&want); err != nil {
		return err
	}
	entries, err := local.handle.NeighList(want.LinkIndex, netlink.FAMILY_V4)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.LinkIndex == want.LinkIndex && entry.IP.Equal(want.IP) &&
			bytes.Equal(entry.HardwareAddr, want.HardwareAddr) && entry.State == netlink.NUD_PERMANENT {
			return nil
		}
	}
	return fmt.Errorf("neighbor verification failed on %s: expected %s -> %s PERMANENT",
		local.device.Attrs().Name, want.IP, want.HardwareAddr)
}
