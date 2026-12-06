// Package controller contains the shared topology input and path algorithms for
// routing controllers. Entities own topology mutations; controllers use copies.
package controller

import "zhanghefan123/security_topology/modules/nodeconfig"

// Node reuses the published endpoint identity. GraphNodeID is the one-based
// graph ID, not the per-role satellite/ground-station ID. PID is a startup hint;
// a controller must resolve it again when the container namespace changes.
type Node struct {
	nodeconfig.Endpoint
	PID             int
	InterfacePrefix string
}

// Link is an immutable projection of an entity-owned physical link. Interface
// names and addresses come from NetworkInterface; live Linux ifindex/carrier
// state and protocol-specific link generations belong to the controllers.
// IPv4 addresses retain their entity CIDR form; only LiR needs to parse them.
type Link struct {
	A, B                   string
	AInterface, BInterface string
	AIPv4, BIPv4           string
}
