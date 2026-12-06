package topology

import "zhanghefan123/security_topology/modules/nodeconfig"

type LinkParam struct {
	ForwardLossPPM int                   `json:"forward_loss_ppm,omitempty"` // 通用正向出站丢包率，与 MAB 故障独立
	ReverseLossPPM int                   `json:"reverse_loss_ppm,omitempty"` // 通用反向出站丢包率，0 表示关闭
	EdgeID         string                `json:"edge_id,omitempty"`
	ForwardFault   *nodeconfig.EdgeFault `json:"forward_fault,omitempty"`
	ReverseFault   *nodeconfig.EdgeFault `json:"reverse_fault,omitempty"`
	SourceNode     NodeParam             `json:"source_node"` // 链路的源节点
	TargetNode     NodeParam             `json:"target_node"` // 链路的目的节点
	LinkType       string                `json:"link_type"`   // 链路的类型 - 可能是接入 access, 也可能是骨干 backbone
}
