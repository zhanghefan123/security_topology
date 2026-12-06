package trafficviz

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// P2PEndpoint 来自拓扑已下发的业务地址与监听端口，不依赖测试任务。
type P2PEndpoint struct {
	Address string
	Port    int
	Network string
}

// P2PSnapshot 的 forward_* 汇总所有节点对、两个方向的实际接收报文。
// 它不是应用有效吞吐：包含 TCP 握手、ACK 和重传，不包含学习反馈。
type P2PSnapshot struct {
	Network     string               `json:"network"`
	State       string               `json:"state"`
	SampledAt   time.Time            `json:"sampled_at"`
	Links       map[string]LinkStats `json:"links"`
	SampleDrops uint64               `json:"sample_drops"`
	SampleError string               `json:"sample_error,omitempty"`
}

type p2pMonitor struct {
	mu     sync.Mutex
	view   P2PSnapshot
	cancel context.CancelFunc
	done   chan struct{}
}

// 首次打开拓扑流量页面时启动一个常驻采集器；后续轮询只取快照。
// 采集失败单独报告，不阻断真实 P2P 或节点传输服务，也不静默循环重建。
func (m *Manager) P2PSnapshot() *P2PSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	if m.p2p == nil {
		endpoints := []P2PEndpoint{}
		for _, n := range m.nodes {
			if n.P2P != nil {
				endpoints = append(endpoints, *n.P2P)
			}
		}
		if len(endpoints) < 2 {
			return nil
		}
		ctx, cancel := context.WithCancel(m.ctx)
		m.p2p = &p2pMonitor{cancel: cancel, done: make(chan struct{}),
			view: P2PSnapshot{State: "preparing", Links: map[string]LinkStats{}}}
		go m.p2p.run(ctx, m.nodes, m.links, endpoints)
	}
	p := m.p2p
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.view
	s.Links = make(map[string]LinkStats, len(p.view.Links))
	for key, value := range p.view.Links {
		s.Links[key] = value
	}
	return &s
}

func (p *p2pMonitor) run(ctx context.Context, nodes []Node, links func() []Link, endpoints []P2PEndpoint) {
	defer close(p.done)
	defer p.cancel()
	fail := func(err error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.view.State, p.view.SampleError = "failed", err.Error()
	}
	network := endpoints[0].Network
	if network == "" {
		network = "IP"
	}
	protocol := nativeProtocol(network)
	if network != "IP" && protocol == 0 {
		fail(fmt.Errorf("不支持 ChainMaker P2P 采样协议 %s", network))
		return
	}
	peers := make(map[netip.Addr]uint16, len(endpoints))
	for _, endpoint := range endpoints {
		mode := endpoint.Network
		if mode == "" {
			mode = "IP"
		}
		addr, err := netip.ParseAddr(endpoint.Address)
		if err != nil || !addr.Is4() || endpoint.Port < 1 || endpoint.Port > 65535 || mode != network || peers[addr] != 0 {
			fail(fmt.Errorf("ChainMaker P2P 采样配置无效：%s:%d", endpoint.Address, endpoint.Port))
			return
		}
		peers[addr] = uint16(endpoint.Port)
	}
	p.mu.Lock()
	p.view.Network = network
	p.mu.Unlock()
	etherType, snapLength := uint16(unix.ETH_P_IP), 4096
	if protocol != 0 {
		snapLength = 65535
	}
	if protocol == nativeMABProtocol {
		etherType = nativeMABDataEtherType
	}
	c, err := startFilteredCapture(ctx, nodes, etherType, snapLength, protocol != 0,
		func(b []byte) (int, int) { return p2pPacket(b, protocol, peers) })
	if err != nil {
		fail(err)
		return
	}
	defer c.close()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			p.mu.Lock()
			p.view.State = "stopped"
			p.mu.Unlock()
			return
		case <-ticker.C:
			stats, drops, sampleErr := c.sample(links)
			p.mu.Lock()
			p.view.State, p.view.SampledAt = "running", time.Now()
			p.view.Links, p.view.SampleDrops, p.view.SampleError = stats, drops, sampleErr
			p.mu.Unlock()
		}
	}
}

// 一次解封装后 O(1) 匹配地址和端口，不为 N*(N-1) 条会话逐个创建采集器。
// 只接受已配置节点之间的 P2P TCP；RPC、管理接口、native 控制/反馈不匹配。
func p2pPacket(b []byte, protocol byte, peers map[netip.Addr]uint16) (int, int) {
	inner, packetBytes := b, 0
	if protocol != 0 {
		inner, packetBytes = nativeInnerIPv4(b, protocol)
	}
	if len(inner) < 40 || inner[0]>>4 != 4 || inner[9] != 6 {
		return 0, 0
	}
	header := int(inner[0]&15) * 4
	total := int(binary.BigEndian.Uint16(inner[2:4]))
	// 非首片没有 TCP 端口；native 发送端已约束 MTU/MSS。
	if header < 20 || header+20 > len(inner) || total < header+20 || binary.BigEndian.Uint16(inner[6:8])&0x1fff != 0 {
		return 0, 0
	}
	tcpHeader := int(inner[header+12]>>4) * 4
	if tcpHeader < 20 || header+tcpHeader > len(inner) || header+tcpHeader > total {
		return 0, 0
	}
	src, dst := netip.AddrFrom4([4]byte(inner[12:16])), netip.AddrFrom4([4]byte(inner[16:20]))
	sourcePort, targetPort := peers[src], peers[dst]
	if src == dst || sourcePort == 0 || targetPort == 0 {
		return 0, 0
	}
	sport := binary.BigEndian.Uint16(inner[header : header+2])
	dport := binary.BigEndian.Uint16(inner[header+2 : header+4])
	if sport != sourcePort && dport != targetPort {
		return 0, 0
	}
	if protocol == 0 {
		packetBytes = total
	}
	return 1, packetBytes
}
