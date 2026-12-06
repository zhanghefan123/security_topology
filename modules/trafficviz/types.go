// Package trafficviz manages bounded test transfers and live P2P link sampling.
package trafficviz

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"
	"zhanghefan123/security_topology/modules/multipath"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

type Node struct {
	MultipathOnDemand bool         `json:"multipath_on_demand,omitempty"`
	P2P               *P2PEndpoint `json:"-"`
	SecPathMab        bool         `json:"sec_path_mab"`
	Name              string       `json:"name"`
	Label             string       `json:"label"`
	PID               int          `json:"-"`
	Port              int          `json:"-"`
	Endpoint          bool         `json:"-"`
	IPv4              bool         `json:"ipv4"`
	LiR               bool         `json:"lir"`
	DynamicLiR        bool         `json:"lir_dynamic,omitempty"`
	GraphID           int          `json:"-"`
	IPv6              bool         `json:"ipv6"`
	SRv6              bool         `json:"srv6"`
	PathValidation    bool         `json:"path_validation"`
	Multipath         string       `json:"multipath,omitempty"`
	MultipathTargets  []string     `json:"multipath_targets,omitempty"`
}

// nativeProtocol 列出页面支持的单目的数据协议；会话建立和反馈由内核管理。
func nativeProtocol(network string) byte {
	switch network {
	case "LIR":
		return 1
	case "ICING":
		return 2
	case "OPT":
		return 3
	case "SELIR":
		return 7
	case "EPIC":
		return 12
	case "ATLAS":
		return 13
	case "MULTIPATH_SELIR":
		return 14
	case "SEC_PATH_MAB":
		return 16
	default:
		return 0
	}
}

func multipathProtocol(network string) bool {
	return network == "ATLAS" || network == "MULTIPATH_SELIR"
}

// usesIPv4Return only changes TCP business replies, not native session control.
func usesIPv4Return(network, transport string) bool {
	if transport != "TCP" {
		return false
	}
	switch network {
	case "ICING", "OPT", "SELIR", "EPIC":
		return true
	default:
		return false
	}
}

// Key matches the topology edge_id or constellation's Cesium entity key.
type Link struct{ Key, Source, Target, SourceInterface, TargetInterface string }

type MABPlan struct {
	Learning nodeconfig.Learning `json:"learning"`
	Hops     int                 `json:"hops"`
	Paths    int                 `json:"paths"`
}

type Request struct {
	MaxPaths    int `json:"max_paths,omitempty"`
	mabPlan     *MABPlan
	MAB         *MABOptions `json:"mab,omitempty"`
	Source      string      `json:"source"`
	Target      string      `json:"target"`
	Network     string      `json:"network"`
	Transport   string      `json:"transport"`
	Duration    int         `json:"duration"`
	PayloadSize int         `json:"payload_size"`
	RateMbps    float64     `json:"rate_mbps"`
}

type MABOptions struct {
	Strategy             int     `json:"strategy"`
	BatchSize            int     `json:"batch_size"`
	MaxSamplingPackets   int     `json:"max_sampling_packets"`
	LearningRate         float64 `json:"learning_rate"`
	MinimumDeliveryRatio float64 `json:"minimum_delivery_ratio"`
}

func (r *Request) prepareMAB() error {
	if r.Network != "SEC_PATH_MAB" {
		r.MAB = nil
		return nil
	}
	if r.MAB == nil {
		r.MAB = &MABOptions{Strategy: 1, BatchSize: 30, MaxSamplingPackets: 60000, LearningRate: 0.01, MinimumDeliveryRatio: 0.9}
	}
	v := *r.MAB
	r.MAB = &v
	if v.Strategy == 0 {
		v.Strategy = 1
	}
	if v.MaxSamplingPackets == 0 {
		v.MaxSamplingPackets = 60000
	}
	if v.Strategy < 1 || v.Strategy > 3 {
		return fmt.Errorf("MAB strategy must be 1, 2 or 3")
	}
	if v.BatchSize < 1 || v.BatchSize > 60000 || v.MaxSamplingPackets < 1 || v.MaxSamplingPackets > 60000 || math.IsNaN(v.LearningRate) || math.IsInf(v.LearningRate, 0) || v.LearningRate <= 0 || v.LearningRate > 1 || math.IsNaN(v.MinimumDeliveryRatio) || math.IsInf(v.MinimumDeliveryRatio, 0) || v.MinimumDeliveryRatio <= 0 || v.MinimumDeliveryRatio >= 1 {
		return fmt.Errorf("MAB 参数无效：批次 1–60000，动态采样上限 1–60000，学习率 (0,1]，最小交付率 (0,1)")
	}
	return nil
}

func (r Request) validate() error {
	if r.Source == "" || r.Source == r.Target {
		return fmt.Errorf("请选择两个不同的传输节点")
	}
	if r.Network != "IP" && r.Network != "IPV6" && r.Network != "SRV6" && nativeProtocol(r.Network) == 0 {
		return fmt.Errorf("网络模式必须是 IP、IPV6、SRV6、LIR、ICING、OPT、SELIR、EPIC、ATLAS、MULTIPATH_SELIR 或 SEC_PATH_MAB")
	}
	if r.Transport != "UDP" && r.Transport != "TCP" {
		return fmt.Errorf("传输协议必须是 UDP 或 TCP")
	}
	if multipathProtocol(r.Network) && r.Transport != "UDP" {
		return fmt.Errorf("页面 Atlas/MULTIPATH_SELIR 测量当前仅支持 UDP")
	}
	if r.Network == "SEC_PATH_MAB" && r.Transport != "UDP" {
		return fmt.Errorf("SEC_PATH_MAB 的 regret 和吞吐量实验仅支持 UDP")
	}
	if r.Duration < 1 || r.Duration > 120 {
		return fmt.Errorf("持续时间必须为 1–120 秒")
	}
	if r.PayloadSize < 24 || r.PayloadSize > 65536 {
		return fmt.Errorf("报文/写入大小必须为 24–65536 字节")
	}
	if (r.Network == "IP" || nativeProtocol(r.Network) != 0) && r.Transport == "UDP" && r.PayloadSize > 548 {
		return fmt.Errorf("IPv4/native 采用内层 MTU 576，UDP 报文大小最多 548 字节")
	}
	if r.RateMbps*1e6/(8*float64(r.PayloadSize)) > 10000 {
		return fmt.Errorf("请增大报文或降低速率：发送频率上限为 10000 次/秒")
	}
	if math.IsNaN(r.RateMbps) || math.IsInf(r.RateMbps, 0) || r.RateMbps < 0.01 || r.RateMbps > 10 {
		return fmt.Errorf("可视化任务的目标发送速率必须为 0.01–10 Mbps")
	}
	return nil
}

type LinkStats struct {
	ForwardPackets uint64  `json:"forward_packets"`
	ReversePackets uint64  `json:"reverse_packets"`
	ForwardBytes   uint64  `json:"forward_bytes"`
	ForwardPPS     float64 `json:"forward_pps"`
	ReversePPS     float64 `json:"reverse_pps"`
}

type Snapshot struct {
	MultipathPlan *multipath.Plan `json:"multipath_plan,omitempty"`
	ID            string          `json:"id"`
	Request
	State                  string                  `json:"state"`
	Error                  string                  `json:"error,omitempty"`
	StartedAt              time.Time               `json:"started_at"`
	SampledAt              time.Time               `json:"sampled_at"`
	Links                  map[string]LinkStats    `json:"links"`
	SampleDrops            uint64                  `json:"sample_drops"`
	SampleError            string                  `json:"sample_error,omitempty"`
	SamplingSupported      bool                    `json:"sampling_supported"`
	SamplingNote           string                  `json:"sampling_note,omitempty"`
	SentBytes              uint64                  `json:"sent_bytes"`
	ReceivedBytes          uint64                  `json:"received_bytes"`
	GoodputMbps            float64                 `json:"goodput_mbps"`
	PathProbabilityHistory *PathProbabilityHistory `json:"path_probability_history,omitempty"`
}

// PathProbabilityHistory 发布后只读，沿用节点返回的稳定 path_id 和路径顺序。
type PathProbabilityHistory struct {
	Paths []struct {
		ID      int   `json:"id"`
		NodeIDs []int `json:"node_ids"`
		LinkIDs []int `json:"link_ids"`
	} `json:"paths"`
	Nodes   map[string]string `json:"nodes"`
	Samples []struct {
		Seconds       float64   `json:"seconds"`
		Decision      uint64    `json:"decision"`
		Probabilities []float64 `json:"probabilities"`
	} `json:"samples"`
	Decisions uint64 `json:"decisions"`
	Stride    uint64 `json:"stride"`
	Error     string `json:"error,omitempty"`
}

type job struct {
	mu     sync.Mutex
	view   Snapshot
	cancel context.CancelFunc
	done   chan struct{}
}

func (j *job) snapshot() Snapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.view
	s.Links = make(map[string]LinkStats, len(j.view.Links))
	for k, v := range j.view.Links {
		s.Links[k] = v
	}
	return s
}
func (j *job) edit(f func(*Snapshot)) { j.mu.Lock(); defer j.mu.Unlock(); f(&j.view) }

func (j *job) requestStop() {
	j.edit(func(s *Snapshot) {
		if s.State == "preparing" || s.State == "running" || s.State == "draining" {
			s.State = "stopping"
		}
	})
	j.cancel()
}

type Manager struct {
	multipathPlanner func(context.Context, string, string, string, int) (*multipath.Plan, error)
	pendingCleanup   func() error
	mabPlanner       func(string, string) (*MABPlan, error)
	mu               sync.Mutex
	ctx              context.Context
	host             string
	nodes            []Node
	links            func() []Link
	current          *job
	p2p              *p2pMonitor
	closed           bool
}

func New(ctx context.Context, host string, nodes []Node, links func() []Link) *Manager {
	return &Manager{ctx: ctx, host: host, nodes: nodes, links: links}
}

// SetMABPlanner must be called before the manager is published.
func (m *Manager) SetMABPlanner(planner func(string, string) (*MABPlan, error)) {
	m.mabPlanner = planner
}

func (m *Manager) SetMultipathPlanner(f func(context.Context, string, string, string, int) (*multipath.Plan, error)) {
	m.multipathPlanner = f
}

func (m *Manager) Stations() []Node {
	return m.Endpoints()
}

func (m *Manager) Endpoints() []Node {
	out := []Node{}
	for _, n := range m.nodes {
		if n.Endpoint && n.Port > 0 {
			out = append(out, n)
		}
	}
	return out
}

func (m *Manager) Snapshot() *Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil {
		return nil
	}
	s := m.current.snapshot()
	return &s
}
func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil || m.current.view.ID != id {
		return fmt.Errorf("传输任务不存在或已被替换")
	}
	select {
	case <-m.current.done:
		return nil
	default:
	}
	m.current.requestStop()
	return nil
}

// Close completes cleanup before network containers/namespaces are removed.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	j := m.current
	p2p := m.p2p
	m.mu.Unlock()
	if p2p != nil {
		p2p.cancel()
	}
	if j != nil {
		j.requestStop()
		<-j.done
	}
	if p2p != nil {
		<-p2p.done
	}
}
