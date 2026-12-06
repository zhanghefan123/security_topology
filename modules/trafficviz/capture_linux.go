package trafficviz

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"
	"runtime"
	"sync"
	"time"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
	"golang.org/x/sys/unix"
)

type flow struct {
	source, target netip.Addr
	port           uint16
	protocol       byte
	native         byte // 0 表示普通 IP，否则为 native transport 数据协议编号。
}
type counts struct{ forward, reverse, bytes uint64 }
type captureNode struct {
	node     Node
	fd       int
	handle   *netlink.Handle
	mu       sync.Mutex
	counts   map[int]counts
	err      string
	drops    uint64
	lastTime time.Time
}
type capture struct {
	nodes  []*captureNode
	cancel context.CancelFunc
	wg     sync.WaitGroup
	last   map[string]counts
}

// Socket creation alone happens in the namespace. An isolated goroutine avoids
// returning a thread to Go's pool if restoring its original namespace fails.
func packetSocket(pid int, etherType uint16) (int, error) {
	type result struct {
		fd  int
		err error
	}
	ch := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		original, err := netns.Get()
		if err != nil {
			runtime.UnlockOSThread()
			ch <- result{-1, err}
			return
		}
		defer original.Close()
		ns, err := netns.GetFromPid(pid)
		if err != nil {
			runtime.UnlockOSThread()
			ch <- result{-1, err}
			return
		}
		defer ns.Close()
		if err = netns.Set(ns); err != nil {
			runtime.UnlockOSThread()
			ch <- result{-1, err}
			return
		}
		var protocol [2]byte
		binary.BigEndian.PutUint16(protocol[:], etherType)
		fd, socketErr := unix.Socket(unix.AF_PACKET, unix.SOCK_DGRAM|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC,
			int(binary.NativeEndian.Uint16(protocol[:])))
		if err = netns.Set(original); err != nil {
			if fd >= 0 {
				unix.Close(fd)
			}
			ch <- result{-1, fmt.Errorf("restore network namespace: %w", err)}
			return
		}
		runtime.UnlockOSThread()
		ch <- result{fd, socketErr}
	}()
	r := <-ch
	return r.fd, r.err
}

func startCapture(ctx context.Context, nodes []Node, f flow) (*capture, error) {
	etherType := uint16(unix.ETH_P_IPV6)
	if f.source.Is4() {
		etherType = unix.ETH_P_IP
	}
	if f.native == nativeMABProtocol {
		// 仅采集 MAB 正向数据；学习反馈和 TCP 的 SELiR 回程不参与着色。
		etherType = nativeMABDataEtherType
	}
	snapLength := 4096
	if f.native != 0 {
		snapLength = 65535
	}
	return startFilteredCapture(ctx, nodes, etherType, snapLength, f.native != 0,
		func(b []byte) (int, int) { return sampledPacket(b, f) })
}

// 测试任务和常驻业务共用命名空间、接收计数及清理流程，仅替换报文匹配器。
func startFilteredCapture(ctx context.Context, nodes []Node, etherType uint16, snapLength int,
	allowBroadcast bool, match func([]byte) (int, int)) (*capture, error) {
	ctx, cancel := context.WithCancel(ctx)
	c := &capture{cancel: cancel, last: map[string]counts{}}
	for _, n := range nodes {
		if err := ctx.Err(); err != nil {
			c.close()
			return nil, err
		}
		ns, err := netns.GetFromPid(n.PID)
		if err != nil {
			c.close()
			return nil, fmt.Errorf("%s namespace: %w", n.Name, err)
		}
		h, err := netlink.NewHandleAt(ns, unix.NETLINK_ROUTE)
		ns.Close()
		if err != nil {
			c.close()
			return nil, err
		}
		if err = h.SetSocketTimeout(time.Second); err != nil {
			h.Close()
			c.close()
			return nil, err
		}
		fd, err := packetSocket(n.PID, etherType)
		if err != nil {
			h.Close()
			c.close()
			return nil, fmt.Errorf("%s: 无法创建报文采集器（需要 NET_RAW/命名空间权限）: %w", n.Name, err)
		}
		// native 协议的变长路径/证明字段位于业务头之前，保留完整报文。
		filter := []unix.SockFilter{{Code: unix.BPF_RET | unix.BPF_K, K: uint32(snapLength)}}
		err = unix.SetsockoptSockFprog(fd, unix.SOL_SOCKET, unix.SO_ATTACH_FILTER, &unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]})
		if err != nil {
			unix.Close(fd)
			h.Close()
			c.close()
			return nil, err
		}
		if err = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF, 4<<20); err != nil {
			unix.Close(fd)
			h.Close()
			c.close()
			return nil, err
		}
		cn := &captureNode{node: n, fd: fd, handle: h, counts: map[int]counts{}, lastTime: time.Now()}
		c.nodes = append(c.nodes, cn)
		c.wg.Add(1)
		go func() { defer c.wg.Done(); cn.read(ctx, snapLength, allowBroadcast, match) }()
	}
	return c, nil
}

func (c *capture) close() {
	c.cancel()
	c.wg.Wait()
	for _, n := range c.nodes {
		unix.Close(n.fd)
		n.handle.Close()
	}
}
func (n *captureNode) read(ctx context.Context, snapLength int, allowBroadcast bool, match func([]byte) (int, int)) {
	buffer := make([]byte, snapLength)
	poll := []unix.PollFd{{Fd: int32(n.fd), Events: unix.POLLIN}}
	for ctx.Err() == nil {
		_, err := unix.Poll(poll, 250)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			n.mu.Lock()
			n.err = err.Error()
			n.mu.Unlock()
			return
		}
		if poll[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			n.mu.Lock()
			n.err = "packet socket unavailable"
			n.mu.Unlock()
			return
		}
		if poll[0].Revents&unix.POLLIN == 0 {
			continue
		}
		for batch := 0; batch < 256 && ctx.Err() == nil; batch++ {
			size, address, err := unix.Recvfrom(n.fd, buffer, unix.MSG_DONTWAIT)
			if err == unix.EAGAIN || err == unix.EWOULDBLOCK {
				break
			}
			if err == unix.EINTR {
				continue
			}
			if err != nil {
				n.mu.Lock()
				n.err = err.Error()
				n.mu.Unlock()
				return
			}
			link, ok := address.(*unix.SockaddrLinklayer)
			if !ok {
				continue
			}
			// 兼容 native 协议的广播 MAC 入站帧；排除出站副本和 OTHERHOST。
			if link.Pkttype != unix.PACKET_HOST && !(allowBroadcast && link.Pkttype == unix.PACKET_BROADCAST) {
				continue
			}
			direction, packetBytes := match(buffer[:size])
			if direction == 0 {
				continue
			}
			n.mu.Lock()
			v := n.counts[link.Ifindex]
			if direction == 1 {
				v.forward++
				v.bytes += uint64(packetBytes)
			} else {
				v.reverse++
			}
			n.counts[link.Ifindex] = v
			n.mu.Unlock()
		}
	}
}

// sampledPacket 将封装识别与公共 IP 流量匹配分开；字节数包含线上网络层封装。
func sampledPacket(b []byte, f flow) (direction, packetBytes int) {
	inner := b
	if f.native != 0 {
		inner, packetBytes = nativeInnerIPv4(b, f.native)
		if inner == nil {
			return 0, 0
		}
	}
	direction = packetDirection(inner, f)
	if direction == 0 {
		return 0, 0
	}
	if f.native == 0 {
		if f.source.Is4() {
			packetBytes = int(binary.BigEndian.Uint16(b[2:4]))
		} else {
			packetBytes = int(binary.BigEndian.Uint16(b[4:6])) + 40
		}
	}
	return direction, packetBytes
}

// Parse IPv6 extension chains and IPv6-in-IPv6 encapsulation. An SRH inline
// packet's final destination is segment[0], not its changing outer destination.
// Non-initial fragments are deliberately excluded; the sender enforces MTU/MSS.
func packetDirection(b []byte, f flow) int {
	if f.source.Is4() {
		if len(b) < 20 || b[0]>>4 != 4 {
			return 0
		}
		size := int(b[0]&15) * 4
		if size < 20 || size+4 > len(b) || int(binary.BigEndian.Uint16(b[2:4])) < size+4 || binary.BigEndian.Uint16(b[6:8])&0x1fff != 0 || b[9] != f.protocol {
			return 0
		}
		src, dst := netip.AddrFrom4([4]byte(b[12:16])), netip.AddrFrom4([4]byte(b[16:20]))
		if src == f.source && dst == f.target && binary.BigEndian.Uint16(b[size+2:size+4]) == f.port {
			return 1
		}
		if src == f.target && dst == f.source && binary.BigEndian.Uint16(b[size:size+2]) == f.port {
			return -1
		}
		return 0
	}

	for depth := 0; depth < 4; depth++ {
		if len(b) < 40 || b[0]>>4 != 6 {
			return 0
		}
		src := netip.AddrFrom16([16]byte(b[8:24]))
		dst := netip.AddrFrom16([16]byte(b[24:40]))
		next, offset := b[6], 40
		for extensions := 0; extensions < 16; extensions++ {
			if offset > len(b) {
				return 0
			}
			switch next {
			case 41:
				b = b[offset:]
				goto inner
			case 0, 43, 60:
				if offset+8 > len(b) {
					return 0
				}
				length := (int(b[offset+1]) + 1) * 8
				if offset+length > len(b) {
					return 0
				}
				if next == 43 && b[offset+2] == 4 {
					if length < 24 || 8+16*(int(b[offset+4])+1) > length {
						return 0
					}
					dst = netip.AddrFrom16([16]byte(b[offset+8 : offset+24]))
				}
				next, offset = b[offset], offset+length
			case 44:
				if offset+8 > len(b) || binary.BigEndian.Uint16(b[offset+2:offset+4])&0xfff8 != 0 {
					return 0
				}
				next, offset = b[offset], offset+8
			case 51:
				if offset+2 > len(b) {
					return 0
				}
				next, offset = b[offset], offset+(int(b[offset+1])+2)*4
			default:
				if next != f.protocol || offset+4 > len(b) {
					return 0
				}
				sport, dport := binary.BigEndian.Uint16(b[offset:offset+2]), binary.BigEndian.Uint16(b[offset+2:offset+4])
				if src == f.source && dst == f.target && dport == f.port {
					return 1
				}
				if src == f.target && dst == f.source && sport == f.port {
					return -1
				}
				return 0
			}
		}
		return 0
	inner:
	}
	return 0
}

func (c *capture) sample(snapshot func() []Link) (map[string]LinkStats, uint64, string) {
	links := snapshot()
	byName := map[string]map[string]string{}
	for _, l := range links {
		if byName[l.Source] == nil {
			byName[l.Source] = map[string]string{}
		}
		byName[l.Source][l.SourceInterface] = l.Key
		if byName[l.Target] == nil {
			byName[l.Target] = map[string]string{}
		}
		byName[l.Target][l.TargetInterface] = l.Key
	}
	out := map[string]LinkStats{}
	var drops uint64
	var sampleErr string
	for _, n := range c.nodes {
		stats, err := unix.GetsockoptTpacketStats(n.fd, unix.SOL_PACKET, unix.PACKET_STATISTICS)
		if err != nil {
			sampleErr = fmt.Sprintf("%s: %v", n.node.Name, err)
		} else {
			n.drops += uint64(stats.Drops)
		}
		drops += n.drops
		interfaces, err := n.handle.LinkList()
		if err != nil {
			sampleErr = fmt.Sprintf("%s: %v", n.node.Name, err)
			continue
		}
		now := time.Now()
		seconds := now.Sub(n.lastTime).Seconds()
		n.lastTime = now
		n.mu.Lock()
		if n.err != "" {
			sampleErr = n.node.Name + ": " + n.err
		}
		for _, intf := range interfaces {
			a := intf.Attrs()
			key := byName[n.node.Name][a.Name]
			value := n.counts[a.Index]
			// Kernel ifindex is the interface lifetime, so handovers do not inherit
			// a removed veth's counters even when its name is reused.
			identity := fmt.Sprintf("%s/%d", n.node.Name, a.Index)
			old := c.last[identity]
			c.last[identity] = value
			if key == "" {
				continue
			}
			s := out[key]
			s.ForwardPackets += value.forward
			s.ReversePackets += value.reverse
			s.ForwardBytes += value.bytes
			if seconds > 0 {
				s.ForwardPPS += float64(value.forward-old.forward) / seconds
				s.ReversePPS += float64(value.reverse-old.reverse) / seconds
			}
			out[key] = s
		}
		n.mu.Unlock()
	}
	// A ground-station handover can occur between the topology and netlink
	// snapshots. Never attribute a new veth's packets to an old endpoint.
	after := snapshot()
	identities := make(map[string]Link, len(links))
	for _, l := range links {
		identities[l.Key] = l
	}
	changed := len(after) != len(links)
	for _, l := range after {
		if identities[l.Key] != l {
			changed = true
		}
	}
	if changed {
		return map[string]LinkStats{}, drops, "链路正在切换，等待下一次采样"
	}
	return out, drops, sampleErr
}
