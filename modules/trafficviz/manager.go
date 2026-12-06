package trafficviz

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
)

func (m *Manager) Start(r Request) (*Snapshot, error) {
	if err := r.prepareMAB(); err != nil {
		return nil, err
	}
	if multipathProtocol(r.Network) {
		if r.MaxPaths == 0 {
			r.MaxPaths = 8
		}
		if r.MaxPaths < 1 || r.MaxPaths > 16 {
			return nil, fmt.Errorf("路径数 K 必须为 1–16")
		}
	}
	if err := r.validate(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx.Err() != nil {
		return nil, fmt.Errorf("网络正在停止")
	}
	if m.current != nil {
		select {
		case <-m.current.done:
		default:
			return nil, fmt.Errorf("请先停止当前传输任务")
		}
	}
	var source, target Node
	for _, n := range m.Endpoints() {
		if n.Name == r.Source {
			source = n
		}
		if n.Name == r.Target {
			target = n
		}
	}
	if source.Name == "" || target.Name == "" {
		return nil, fmt.Errorf("源节点和目标节点必须属于当前运行网络，并启用传输服务")
	}
	if r.Network == "SEC_PATH_MAB" && (!source.SecPathMab || !target.SecPathMab || m.mabPlanner == nil) {
		return nil, fmt.Errorf("SEC_PATH_MAB 需要源目标具备按任务学习能力")
	}
	if r.Network == "SRV6" && (!source.SRv6 || !target.SRv6) {
		return nil, fmt.Errorf("两个节点都需要启用 SRv6")
	}
	if r.Network == "IPV6" && (!source.IPv6 || !target.IPv6) {
		return nil, fmt.Errorf("普通 IPv6 需要启用 OSPFv3")
	}
	if r.Network == "IP" && (!source.IPv4 || !target.IPv4) || r.Network == "LIR" && (!source.LiR || !target.LiR) {
		return nil, fmt.Errorf("两个节点都需要启用所选协议")
	}
	if multipathProtocol(r.Network) {
		if !(source.MultipathOnDemand && target.MultipathOnDemand && m.multipathPlanner != nil) && (source.Multipath != r.Network || target.Multipath != r.Network || !slices.Contains(source.MultipathTargets, target.Name)) {
			return nil, fmt.Errorf("需要启用对应多路径协议、类型 3 路由表，并为所选源和目标配置多路径")
		}
	} else if nativeProtocol(r.Network) > 1 && (!source.PathValidation || !target.PathValidation) {
		return nil, fmt.Errorf("两个节点都需要启用路径验证，并使用类型 2 路由表")
	}
	if usesIPv4Return(r.Network, r.Transport) && (!source.IPv4 || !target.IPv4) {
		return nil, fmt.Errorf("路径验证 TCP 使用 IPv4 业务回程，请为两端启用 OSPFv2")
	}
	if r.Network == "SEC_PATH_MAB" {
		var err error
		r.mabPlan, err = m.mabPlanner(source.Name, target.Name)
		if err != nil {
			return nil, err
		}
		if r.MAB.Strategy == 3 && r.MAB.BatchSize*r.mabPlan.Hops > 60000 {
			return nil, fmt.Errorf("path MAB batch size multiplied by max hops must not exceed 60000")
		}
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	id := "web-" + hex.EncodeToString(token[:])
	port := 20000 + int(binary.BigEndian.Uint16(token[:2]))%20000
	ctx, cancel := context.WithTimeout(m.ctx, time.Duration(r.Duration+75)*time.Second)
	j := &job{view: Snapshot{ID: id, Request: r, State: "preparing", StartedAt: time.Now(), SamplingSupported: true, Links: map[string]LinkStats{}}, cancel: cancel, done: make(chan struct{})}
	m.current = j
	go m.run(ctx, j, source, target, port, m.pendingCleanup)
	s := j.snapshot()
	return &s, nil
}

func (m *Manager) run(ctx context.Context, j *job, source, target Node, port int, previousCleanup func() error) {
	defer close(j.done)
	defer j.cancel()
	view := j.snapshot()
	r, id := view.Request, view.ID
	var runErr error
	var sampler *capture
	var sampleCancel context.CancelFunc
	var sampleDone chan struct{}
	// Record attempts before requests: a timed-out request may have started a job.
	serverAttempted, clientAttempted := false, false
	cleanupFailed := false
	defer func() {
		if sampleCancel != nil {
			sampleCancel()
			<-sampleDone
		}
		if sampler != nil {
			sampler.close()
		}
		cleanupErr := m.cleanupTransfer(j, source, target, serverAttempted, clientAttempted)
		if cleanupErr != nil {
			cleanupFailed = true
			runErr = errors.Join(runErr, cleanupErr)
			m.mu.Lock()
			m.pendingCleanup = func() error { return m.cleanupTransfer(j, source, target, serverAttempted, clientAttempted) }
			m.mu.Unlock()
		}

		j.edit(func(s *Snapshot) {
			stopped := s.State == "stopping" || m.ctx.Err() != nil
			s.State = "completed"
			if stopped {
				s.State = "cancelled"
			}
			if runErr != nil && !(stopped && errors.Is(runErr, context.Canceled) && !cleanupFailed) {
				s.State = "failed"
				s.Error = runErr.Error()
			}
			for k, stats := range s.Links {
				stats.ForwardPPS = 0
				stats.ReversePPS = 0
				s.Links[k] = stats
			}
		})
	}()

	if previousCleanup != nil {
		if runErr = previousCleanup(); runErr != nil {
			cleanupFailed = true
			return
		}
		m.mu.Lock()
		m.pendingCleanup = nil
		m.mu.Unlock()
	}
	if multipathProtocol(r.Network) && source.MultipathOnDemand {
		plan, err := m.multipathPlanner(ctx, source.Name, target.Name, r.Network, r.MaxPaths)
		if err != nil {
			runErr = err
			return
		}
		j.edit(func(s *Snapshot) { s.MultipathPlan = plan; s.SamplingNote = plan.Note })
		if runErr = m.installMultipath(ctx, j, plan); runErr != nil {
			return
		}
	}
	var a, b trafficInfo
	if runErr = m.call(ctx, source, "/trafficInfo", map[string]any{}, &a); runErr != nil {
		return
	}
	if runErr = m.call(ctx, target, "/trafficInfo", map[string]any{}, &b); runErr != nil {
		return
	}
	if a.Name != source.Name || b.Name != target.Name || a.Version != 1 || b.Version != 1 || !a.Ephemeral || !b.Ephemeral {
		runErr = fmt.Errorf("节点镜像不支持内存传输任务，请更新统一节点镜像并重新启动网络")
		return
	}
	var src, dst netip.Addr
	var err error
	var budget routeBudget
	var checkRoute func(context.Context) error
	ipv4 := r.Network == "IP" || nativeProtocol(r.Network) != 0
	if ipv4 {
		if r.Network == "SEC_PATH_MAB" && (!a.MAB.Enabled || !b.MAB.Enabled || !a.MAB.OnDemand || !b.MAB.OnDemand) {
			runErr = fmt.Errorf("请更新节点镜像以支持按传输任务初始化 MAB")
			return
		}
		if r.Network == "SEC_PATH_MAB" && a.MAB.CandidateModel != "simple_paths_v1" {
			runErr = fmt.Errorf("源节点镜像不支持全部简单路径 MAB，请更新节点镜像并重新创建拓扑")
			return
		}
		if r.Network != "SEC_PATH_MAB" && (!a.Unicast.Measured || !b.Unicast.Measured || !slices.Contains(a.Unicast.Networks, r.Network) || !slices.Contains(b.Unicast.Networks, r.Network)) {
			runErr = fmt.Errorf("节点镜像不支持所选 %s 单播测量任务，请更新统一节点镜像并检查协议配置", r.Network)
			return
		}
		if nativeProtocol(r.Network) != 0 && (!a.Unicast.MappingLeases || !b.Unicast.MappingLeases) {
			runErr = fmt.Errorf("节点镜像不支持按任务释放映射，请更新统一节点镜像")
			return
		}
		if usesIPv4Return(r.Network, r.Transport) && (!a.Unicast.TCPIPv4Return || !b.Unicast.TCPIPv4Return) {
			runErr = fmt.Errorf("节点镜像不支持路径验证 TCP 的 IPv4 业务回程，请更新两端节点镜像")
			return
		}
		if multipathProtocol(r.Network) && !slices.Contains(a.Unicast.MultipathDestinations[r.Network], target.Name) {
			runErr = fmt.Errorf("源节点镜像缺少所选目的的多路径配置，请更新镜像并重建拓扑")
			return
		}
		if r.Network == "SELIR" || r.Network == "MULTIPATH_SELIR" || r.Network == "EPIC" {
			version, peerVersion := a.Unicast.SELiRType, b.Unicast.SELiRType
			if r.Network == "EPIC" {
				version, peerVersion = a.Unicast.EPICType, b.Unicast.EPICType
			}
			if version != peerVersion || (version != "1" && version != "2") {
				runErr = fmt.Errorf("两端 %s 版本配置不一致或无效，请重新生成统一拓扑配置", r.Network)
				return
			}
		}
		src, err = netip.ParseAddr(a.Unicast.Service)
		if err != nil || !src.Is4() {
			runErr = fmt.Errorf("源节点没有有效 IPv4 业务地址")
			return
		}
		dst, err = netip.ParseAddr(b.Unicast.Service)
		if err != nil || !dst.Is4() {
			runErr = fmt.Errorf("目标节点没有有效 IPv4 业务地址")
			return
		}
		if a.Unicast.Destinations[target.Name].IPv4 != dst.String() || b.Unicast.Destinations[source.Name].IPv4 != src.String() {
			runErr = fmt.Errorf("两个节点配置中的 IPv4 业务地址不一致")
			return
		}
		if r.Network == "LIR" && (source.DynamicLiR || target.DynamicLiR) {
			if runErr = m.waitDynamicLiR(ctx, source, target, r.Transport == "TCP"); runErr != nil {
				return
			}
			j.edit(func(s *Snapshot) {
				s.SamplingNote = "LiR 随星座链路变化动态选路；换星期间可能丢包或重传。链路着色统计封装业务报文，接收吞吐统计应用数据。"
			})
		}
		protocol := byte(17)
		if r.Transport == "TCP" {
			protocol = 6
		}
		if r.Network == "SEC_PATH_MAB" {
			j.edit(func(s *Snapshot) {
				s.SamplingNote = "SEC_PATH_MAB 按正向 UDP 数据包着色；学习反馈不参与链路采样。接收有效吞吐只统计应用数据。"
			})
		}
		if usesIPv4Return(r.Network, r.Transport) {
			j.edit(func(s *Snapshot) {
				s.SamplingNote = "正向路径验证／业务回程 IPv4。链路仅采样正向封装报文，包含握手和重传；不包含反向 TCP ACK、返回数据及会话控制。接收有效吞吐只统计应用数据。"
			})
		}
		sampler, runErr = startCapture(ctx, m.nodes, flow{source: src, target: dst, port: uint16(port), protocol: protocol, native: nativeProtocol(r.Network)})
		if runErr != nil {
			return
		}
	} else {
		addressA, addressB := a.IPv6, b.IPv6
		if r.Network == "SRV6" {
			addressA, addressB = a.SRv6, b.SRv6
		}
		src, err = netip.ParseAddr(addressA.Service)
		if err != nil || !src.Is6() {
			runErr = fmt.Errorf("源节点 %s 缺少有效的 %s 业务地址，请更新节点镜像并重新生成拓扑配置", source.Name, r.Network)
			return
		}
		dst, err = netip.ParseAddr(addressB.Service)
		if err != nil || !dst.Is6() {
			runErr = fmt.Errorf("目标节点 %s 缺少有效的 %s 业务地址，请更新节点镜像并重新生成拓扑配置", target.Name, r.Network)
			return
		}
		configuredDestination, err := netip.ParseAddr(addressA.Destinations[target.Name].IPv6)
		if err != nil || configuredDestination != dst {
			runErr = fmt.Errorf("源站配置中的目标地址与目标站业务地址不一致")
			return
		}
		if r.Network == "IPV6" && (!a.IPv6.Enabled || !b.IPv6.Enabled) || r.Network == "SRV6" && (!a.SRv6Enabled || !b.SRv6Enabled) {
			runErr = fmt.Errorf("节点未启用所选网络模式")
			return
		}
		var route struct {
			Ready  bool   `json:"ready"`
			Reason string `json:"reason"`
		}
		if runErr = m.call(ctx, source, "/ipv6RouteStatus", map[string]any{"destination": target.Name, "network_layer": r.Network}, &route); runErr != nil {
			return
		}
		if !route.Ready {
			runErr = fmt.Errorf("源站路由尚未就绪: %s", route.Reason)
			return
		}
		protocol := byte(17)
		if r.Transport == "TCP" {
			protocol = 6
		}
		sampler, runErr = startCapture(ctx, m.nodes, flow{source: src, target: dst, port: uint16(port), protocol: protocol})
		if runErr != nil {
			return
		}
		budget, err = sampler.readRouteBudget(ctx, source, target, src, dst, r.Network == "SRV6", m.links())
		if err != nil {
			runErr = err
			return
		}
		if runErr = budget.validate(r); runErr != nil {
			return
		}
		// TCP MSS is fixed when the connection is established. Do not silently
		// continue with a route whose encapsulation no longer fits that budget.
		if r.Network == "SRV6" {
			checkRoute = func(checkCtx context.Context) error {
				current, err := sampler.readRouteBudget(checkCtx, source, target, src, dst, true, m.links())
				if err != nil {
					return fmt.Errorf("传输期间无法确认 SRv6 路由/MTU，请等待路由稳定后重试: %w", err)
				}
				if err = current.validate(r); err != nil {
					return fmt.Errorf("SRv6 路径变化后无法继续传输: %w", err)
				}
				if r.Transport == "TCP" && current.innerMTU() < budget.innerMTU() {
					return fmt.Errorf("SRv6 路径变化后可用内层 MTU 从 %d 降至 %d（当前最大 %d 个 SID），无法容纳本次 TCP MSS；请重新发起传输", budget.innerMTU(), current.innerMTU(), current.segments)
				}
				return nil
			}
		}

	}
	if sampler != nil {
		sampleCtx, cancel := context.WithCancel(ctx)
		sampleCancel = cancel
		sampleDone = make(chan struct{})
		go func() {
			defer close(sampleDone)
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-sampleCtx.Done():
					return
				case <-ticker.C:
					links, drops, err := sampler.sample(m.links)
					j.edit(func(s *Snapshot) {
						s.Links = links
						s.SampleDrops = drops
						s.SampleError = err
						s.SampledAt = time.Now()
					})
				}
			}
		}()
	}
	payload := map[string]any{"experiment_name": id, "selected_network_layer": r.Network, "transport_protocol": r.Transport,
		"native_transport": true, "processes": 1, "duration_seconds": r.Duration, "timeout_seconds": 10,
		"buffer_size": r.PayloadSize, "interval": float64(r.PayloadSize) * 8 / (r.RateMbps * 1e6),
		"srv6_link_mtu": budget.mtu, "srv6_max_segments": budget.segments, "persist_result": false,
		"role": "server", "listen_port": port, "ip_version": "Ipv6"}
	if ipv4 {
		payload["measured_unicast"] = true
		payload["native_mtu"] = 576
		payload["timeout_seconds"] = 30
		payload["ip_version"] = "Ipv4"
		payload["source_node"] = source.Name
	}
	if r.Network == "SEC_PATH_MAB" {
		payload["measured_unicast"] = false
		payload["web_mab"] = true
		payload["mab"] = r.MAB
		payload["mab_plan"] = r.mabPlan
		payload["timeout_seconds"] = 60
	}
	serverAttempted = true
	if runErr = m.call(ctx, target, "/startTraffic", payload, nil); runErr != nil {
		return
	}
	readyTimeout := 12 * time.Second
	if ipv4 {
		readyTimeout = 35 * time.Second
	}
	readyCtx, readyCancel := context.WithTimeout(ctx, readyTimeout)
	_, runErr = m.waitChecked(readyCtx, target, id, "server", true, checkRoute)
	readyCancel()
	if runErr != nil {
		return
	}
	if checkRoute != nil {
		if runErr = checkRoute(ctx); runErr != nil {
			return
		}
	}
	payload["role"] = "client"
	if r.Network == "SEC_PATH_MAB" {
		payload["timeout_seconds"] = 30
	}
	payload["destination_port"] = port
	payload["destinations"] = []string{target.Name}
	if !ipv4 {
		payload["source_ipv6"] = src.String()
	}
	payload["transmission_pattern"] = "duration"
	clientAttempted = true
	if runErr = m.call(ctx, source, "/startTraffic", payload, nil); runErr != nil {
		return
	}
	if r.Network == "SEC_PATH_MAB" {
		for {
			var status remoteJob
			if runErr = m.call(ctx, source, "/trafficJobStatus", map[string]any{"experiment_name": id, "role": "client"}, &status); runErr != nil {
				return
			}
			if status.Ready || status.State != "running" {
				break
			}
			if runErr = pause(ctx, 200*time.Millisecond); runErr != nil {
				return
			}
		}
	}
	j.edit(func(s *Snapshot) {
		if s.State != "stopping" {
			s.State = "running"
		}
	})
	var sent, received remoteJob
	sent, runErr = m.waitChecked(ctx, source, id, "client", false, checkRoute)
	j.edit(func(s *Snapshot) {
		s.SentBytes = sent.Result.SentBytes
		if sent.PathProbabilityHistory != nil {
			s.PathProbabilityHistory = sent.PathProbabilityHistory
		}
	})
	if runErr != nil {
		return
	}
	j.edit(func(s *Snapshot) {
		if s.State != "stopping" {
			s.State = "draining"
		}
	})
	if r.Transport == "UDP" {
		counts := []uint64{}
		for _, stream := range sent.Result.Streams {
			counts = append(counts, stream.SentPackets)
		}
		if runErr = m.call(ctx, target, "/finishTraffic", map[string]any{"experiment_name": id, "role": "server", "sent_packets": counts}, nil); runErr != nil {
			return
		}
	}
	received, runErr = m.waitChecked(ctx, target, id, "server", false, checkRoute)
	j.edit(func(s *Snapshot) {
		s.ReceivedBytes = received.Result.ReceivedBytes
		s.GoodputMbps = received.Result.GoodputMbps
	})
	if sampler != nil {
		// Freeze a final snapshot before closing sockets; never race the sampler.
		sampleCancel()
		<-sampleDone
		sampleCancel = nil
		links, drops, sampleError := sampler.sample(m.links)
		j.edit(func(s *Snapshot) {
			s.Links = links
			s.SampleDrops = drops
			s.SampleError = sampleError
			s.SampledAt = time.Now()
		})
	}
}

// cleanupTransfer is idempotent: failed cleanup is retried before another task.
func (m *Manager) cleanupTransfer(j *job, source, target Node, serverAttempted, clientAttempted bool) error {
	view := j.snapshot()
	r, id := view.Request, view.ID
	var runErr error
	cleanupFailed := false
	// Stop only this experiment's jobs, including after partial startup.
	for _, endpoint := range []struct {
		node      Node
		role      string
		attempted bool
	}{{source, "client", clientAttempted}, {target, "server", serverAttempted}} {
		if !endpoint.attempted {
			continue
		}
		// Give each end its own budget so an unreachable source cannot
		// consume the destination's opportunity to receive a stop request.
		cleanupTimeout := 5 * time.Second
		if nativeProtocol(r.Network) != 0 {
			// Native preparation has a 15-second control-request budget.
			// Wait for it to return before removing the node namespaces.
			cleanupTimeout = 20 * time.Second
		}
		cleanupCtx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		payload := map[string]any{"experiment_name": id, "role": endpoint.role}
		var status remoteJob
		err := m.call(cleanupCtx, endpoint.node, "/stopTraffic", payload, &status)
		// An unsuccessful start can legitimately leave no matching remote job.
		if err != nil {
			cancel()
			if !strings.Contains(err.Error(), "unknown traffic job") {
				cleanupFailed = true
				runErr = errors.Join(runErr, fmt.Errorf("停止 %s 失败: %w", endpoint.node.Name, err))
			}
			continue
		}
		for status.State == "running" {
			if err = pause(cleanupCtx, 100*time.Millisecond); err != nil {
				break
			}
			if err = m.call(cleanupCtx, endpoint.node, "/trafficJobStatus", payload, &status); err != nil {
				break
			}
		}
		cancel()
		if err != nil {
			cleanupFailed = true
			runErr = errors.Join(runErr, fmt.Errorf("等待 %s 停止: %w", endpoint.node.Name, err))
		}
		j.edit(func(s *Snapshot) {
			if endpoint.role == "client" && status.PathProbabilityHistory != nil {
				s.PathProbabilityHistory = status.PathProbabilityHistory
			}
			if endpoint.role == "client" && status.Result.SentBytes > s.SentBytes {
				s.SentBytes = status.Result.SentBytes
			}
			if endpoint.role == "server" && status.Result.ReceivedBytes > s.ReceivedBytes {
				s.ReceivedBytes = status.Result.ReceivedBytes
				s.GoodputMbps = status.Result.GoodputMbps
			}
		})
	}
	// 两端均已退出才释放映射，避免 TCP 回执/关闭握手仍在使用回程。
	// 所有节点都按任务 token 清理，覆盖中间建立记录和部分准备成功的情况。
	if nativeProtocol(r.Network) != 0 && clientAttempted && !cleanupFailed {
		payload := map[string]any{"experiment_name": id, "source": source.Name, "target": target.Name}
		cleanupNodes := m.Endpoints()
		if multipathProtocol(r.Network) && source.MultipathOnDemand {
			filtered := []Node{}
			for _, n := range cleanupNodes {
				if n.MultipathOnDemand {
					filtered = append(filtered, n)
				}
			}
			cleanupNodes = filtered
		}
		if r.Network == "LIR" && source.DynamicLiR {
			// 动态 LiR 只在业务两端安装任务映射；路由快照由星座控制器管理。
			cleanupNodes = []Node{source, target}
		}
		for _, node := range cleanupNodes {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := m.call(cleanupCtx, node, "/releaseNativeTransport", payload, nil)
			cancel()
			if err != nil {
				cleanupFailed = true
				runErr = errors.Join(runErr, fmt.Errorf("清理 %s 协议映射失败: %w", node.Name, err))
			}
		}
	}
	return runErr
}
