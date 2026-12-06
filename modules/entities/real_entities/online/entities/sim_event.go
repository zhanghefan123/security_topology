package entities

import "zhanghefan123/security_topology/modules/nodeconfig"

type SimEvent struct {
	StartEpoch  int
	UpdateEdges []*UpdateEdge
}
type UpdateEdge struct {
	EdgeID string
	Fault  nodeconfig.EdgeFault
}
