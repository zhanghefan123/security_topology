package topology

import (
	"context"
	"fmt"
	"sort"
	"time"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/nodecontrol"
	"zhanghefan123/security_topology/modules/trafficviz"
	"zhanghefan123/security_topology/services/http_server/params/network"
)

type MABPeerStatus struct {
	ProbeSubmitted         uint64                             `json:"probe_submitted"`
	ProbePackets           uint64                             `json:"probe_packets"`
	ProbePayloadBytes      uint64                             `json:"probe_payload_bytes"`
	BusinessPackets        uint64                             `json:"business_packets"`
	RejectedProbes         uint64                             `json:"rejected_probes"`
	Inflight               uint32                             `json:"inflight"`
	Remaining              uint32                             `json:"remaining"`
	CompletedBatches       uint64                             `json:"completed_batches"`
	ModelUpdates           uint64                             `json:"model_updates"`
	FeedbackBatches        uint64                             `json:"feedback_batches"`
	SharedAppliedVersion   uint64                             `json:"shared_applied_version"`
	CancelledBatches       uint64                             `json:"cancelled_batches"`
	Target                 string                             `json:"target"`
	Phase                  string                             `json:"phase"`
	Error                  string                             `json:"error"`
	StatusError            string                             `json:"status_error"`
	Batches                uint64                             `json:"batches"`
	PathProbabilityHistory *trafficviz.PathProbabilityHistory `json:"path_probability_history,omitempty"`
}

// MABEdgeQuality 是真实 UDP 反馈推算的段损失；nil 表示未知或观测过期。
type MABEdgeQuality struct {
	EdgeID       string   `json:"edge_id"`
	Loss         *float64 `json:"loss"`
	AgeMS        *uint64  `json:"age_ms"`
	Version      uint64   `json:"version"`
	Contributors uint32   `json:"contributors"`
}

// MABSharedQuality 属于一个源节点；详细条目只返回所选目标的候选边。
type MABSharedQuality struct {
	Policy            string           `json:"policy"`
	Version           uint64           `json:"version"`
	WindowMS          uint32           `json:"window_ms"`
	MaxAgeMS          uint32           `json:"max_age_ms"`
	Edges             uint32           `json:"edges"`
	ObservedEdges     uint32           `json:"observed_edges"`
	AcceptedBatches   uint64           `json:"accepted_batches"`
	DuplicateBatches  uint64           `json:"duplicate_batches"`
	StaleObservations uint64           `json:"stale_observations"`
	Qualities         []MABEdgeQuality `json:"qualities,omitempty"`
}

type ChainMakerMABStatus struct {
	LearningPolicy string                   `json:"learning_policy"`
	SharedQuality  *MABSharedQuality        `json:"shared_quality,omitempty"`
	Probe          *network.MABProbe        `json:"probe,omitempty"`
	Source         string                   `json:"source"`
	Phase          string                   `json:"phase"`
	Error          string                   `json:"error"`
	CandidateModel string                   `json:"candidate_model"`
	Peers          map[string]MABPeerStatus `json:"peers"`
	Peer           *MABPeerStatus           `json:"peer,omitempty"`
}

type NodeMABSnapshot struct {
	Enabled    bool                 `json:"enabled"`
	Reason     string               `json:"reason,omitempty"`
	CapturedAt time.Time            `json:"captured_at"`
	Targets    []string             `json:"targets"`
	Status     *ChainMakerMABStatus `json:"status,omitempty"`
}

// NodeMABStatus reads one managed node. Only the selected peer includes history.
// Host, port and RPC path come from backend configuration, never browser input.
func (t *Topology) NodeMABStatus(ctx context.Context, name, target string) (*NodeMABSnapshot, error) {
	abstract := t.AbstractNodesMap[name]
	if abstract == nil {
		return nil, fmt.Errorf("节点不属于当前拓扑")
	}
	n, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return nil, err
	}
	view := &NodeMABSnapshot{Targets: []string{}}
	if n.Config == nil || n.Config.Node["node_role"] != "chainmaker" || n.Config.Node["chainmaker_p2p"] != "SEC_PATH_MAB" {
		view.Reason = "该节点未启用 ChainMaker SEC_PATH_MAB 自动学习"
		view.CapturedAt = time.Now()
		return view, nil
	}
	if n.ContainerId == "" {
		return nil, fmt.Errorf("节点容器尚未创建或已移除")
	}
	for peer := range n.Config.Learning.Peers {
		view.Targets = append(view.Targets, peer)
	}
	sort.Strings(view.Targets)
	if target != "" {
		if _, ok := n.Config.Learning.Peers[target]; !ok {
			return nil, fmt.Errorf("目标不属于该节点的 MAB 对端")
		}
	}
	port, err := nodeconfig.TrafficControlPort(n.Config)
	if err != nil {
		return nil, err
	}
	request := map[string]string{}
	if target != "" {
		request["target"] = target
	}
	status := &ChainMakerMABStatus{}
	if err := nodecontrol.Call(ctx, configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress,
		port, name, "/chainmakerMABStatus", request, status); err != nil {
		return nil, err
	}
	if status.Source != "" && status.Source != name {
		return nil, fmt.Errorf("节点返回的 MAB 源名称不一致")
	}
	if status.Peer != nil && status.Peer.Target != target {
		return nil, fmt.Errorf("节点返回的 MAB 目标名称不一致")
	}
	view.Enabled, view.Status, view.CapturedAt = true, status, time.Now()
	return view, nil
}
