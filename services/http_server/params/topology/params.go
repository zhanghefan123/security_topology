package topology

import (
	"zhanghefan123/security_topology/services/http_server/params/network"
)

// TopologyParams 拓扑相关参数
type TopologyParams struct {
	Protocols    *network.Protocols `json:"protocols,omitempty"`
	Nodes        []NodeParam        `json:"nodes"`
	Links        []LinkParam        `json:"links"`
	PerLinkDelay float64            `json:"per_link_delay"`
}
