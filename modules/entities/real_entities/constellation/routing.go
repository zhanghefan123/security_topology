package constellation

import (
	"fmt"

	routing "zhanghefan123/security_topology/modules/controller"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
)

// routingNodes is used during initialization/start, before topology workers run.
func (c *Constellation) routingNodes() []*node.AbstractNode {
	all := append([]*node.AbstractNode{}, c.SatelliteAbstractNodes...)
	return append(all, c.GroundStationAbstractNodes...)
}

// routingNode copies the endpoint already published by PopulateNodeBasics.
// Controllers never invent a second graph ID, service address or control port.
func routingNode(abstract *node.AbstractNode) (routing.Node, error) {
	n, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return routing.Node{}, err
	}
	if n.Config == nil {
		return routing.Node{}, fmt.Errorf("%s: missing node configuration", n.ContainerName)
	}
	for _, endpoint := range n.Config.Endpoints {
		if endpoint.Name == n.ContainerName {
			if endpoint.GraphNodeID != int(abstract.ID()+1) {
				return routing.Node{}, fmt.Errorf("%s: endpoint graph ID does not match entity", n.ContainerName)
			}
			return routing.Node{Endpoint: endpoint, PID: n.Pid,
				InterfacePrefix: n.Config.Node["business_interface_prefix"]}, nil
		}
	}
	return routing.Node{}, fmt.Errorf("%s: missing published endpoint", n.ContainerName)
}

// routingLinkSnapshot copies topology-owned values while holding stateMu.
// Protocols then intersect this logical topology with their live device state.
func (c *Constellation) routingLinkSnapshot() []routing.Link {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	links := make([]routing.Link, 0, len(c.AllSatelliteLinks)+len(c.AllGroundSatelliteLinks))
	appendLink := func(l *link.AbstractLink) {
		if l == nil || l.SourceInterface == nil || l.TargetInterface == nil || l.SourceContainerName == "" || l.TargetContainerName == "" {
			return
		}
		links = append(links, routing.Link{A: l.SourceContainerName, B: l.TargetContainerName,
			AInterface: l.SourceInterface.IfName, BInterface: l.TargetInterface.IfName,
			AIPv4: l.SourceInterface.SourceIpv4Addr, BIPv4: l.TargetInterface.SourceIpv4Addr})
	}
	for _, l := range c.AllSatelliteLinks {
		if !c.islAvailableLocked(l) {
			continue
		}
		appendLink(l)
	}
	for _, l := range c.AllGroundSatelliteLinks {
		if l != nil && l.Status {
			appendLink(l)
		}
	}
	return links
}

// runRoutingController uses the constellation's existing cancellation and join
// lifecycle. Protocol-specific synchronous preparation must finish first.
func (c *Constellation) runRoutingController(worker routing.Worker) {
	c.stateMu.Lock()
	c.resources.controllers = append(c.resources.controllers, worker)
	c.stateMu.Unlock()
	c.resources.launch(func() { worker.Run(c.ServiceContext) })
}

// Called with stateMu held; workers must not read the topology in Notify.
func (c *Constellation) notifyRoutingControllersLocked() {
	routing.NotifyAll(c.resources.controllers)
}
