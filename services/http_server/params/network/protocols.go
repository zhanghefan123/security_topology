package network

import (
	"bytes"
	"encoding/json"
)

// Protocols is the fixed topology's authoritative startup selection.
// Legacy FRR fields are derived from it at the configuration boundary.
type Protocols struct {
	MultipathOnDemand bool `json:"multipath_on_demand" mapstructure:"multipath_on_demand"`
	// ChainMakerP2P selects the carrier of real blockchain peer connections.
	// Empty legacy values resolve to IP; enabling LiR alone does not opt in.
	ChainMakerP2P        string         `json:"chainmaker_p2p" mapstructure:"chainmaker_p2p"`
	ChainMakerMAB        *ChainMakerMAB `json:"chainmaker_mab,omitempty" mapstructure:"chainmaker_mab"`
	OSPFv2               bool           `json:"ospfv2" mapstructure:"ospfv2"`
	OSPFv3               bool           `json:"ospfv3" mapstructure:"ospfv3"`
	SRv6                 bool           `json:"srv6" mapstructure:"srv6"`
	LiR                  bool           `json:"lir" mapstructure:"lir"`
	PathValidation       bool           `json:"path_validation" mapstructure:"path_validation"`
	RoutingTableType     int            `json:"routing_table_type" mapstructure:"routing_table_type"`
	MultipathRoutingType int            `json:"multipath_routing_type,omitempty" mapstructure:"multipath_routing_type"`
	SecPathMab           int            `json:"sec_path_mab" mapstructure:"sec_path_mab"`
}

// ChainMakerMAB 为每个对端配置独立 UDP 探测与异步固定批次学习。
type ChainMakerMAB struct {
	Probe                *MABProbe `json:"probe,omitempty" mapstructure:"probe"`
	BatchSize            int       `json:"batch_size" mapstructure:"batch_size"`
	LearningRate         float64   `json:"learning_rate" mapstructure:"learning_rate"`
	MinimumDeliveryRatio float64   `json:"minimum_delivery_ratio" mapstructure:"minimum_delivery_ratio"`
}

// MABProbe 按 UDP 包限制探测预算；载荷长度包含 16 字节批次标识，不含 IP/UDP 头。
type MABProbe struct {
	PeerPPS      int `json:"peer_pps" mapstructure:"peer_pps"`
	NodePPS      int `json:"node_pps" mapstructure:"node_pps"`
	PayloadBytes int `json:"payload_bytes" mapstructure:"payload_bytes"`
}

func DefaultMABProbe() MABProbe {
	return MABProbe{PeerPPS: 1000, NodePPS: 3000, PayloadBytes: 512}
}

// UnmarshalJSON 拒绝旧补偿字段及拼写错误，避免旧配置被静默忽略。
func (m *ChainMakerMAB) UnmarshalJSON(data []byte) error {
	type plain ChainMakerMAB
	var value plain
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*m = ChainMakerMAB(value)
	return nil
}

func (p *Protocols) UsesChainMakerMAB() bool {
	return p != nil && p.ChainMakerP2P == "SEC_PATH_MAB"
}

// UsesNativeChainMakerP2P is shared by configuration, container creation and readiness.
// Unknown carriers must not silently enable a runtime; the input boundary rejects them.
func (p *Protocols) UsesNativeChainMakerP2P() bool {
	if p == nil {
		return false
	}
	switch p.ChainMakerP2P {
	case "LIR", "ICING", "OPT", "SELIR", "EPIC", "SEC_PATH_MAB":
		return true
	default:
		return false
	}
}
