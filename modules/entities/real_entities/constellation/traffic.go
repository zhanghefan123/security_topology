package constellation

import (
	"fmt"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/trafficviz"
)

// Call under the HTTP simulation lifecycle lock. The manager owns copied node
// identities and is joined by Remove before namespaces can disappear.
func (c *Constellation) TrafficManager() (*trafficviz.Manager, error) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	if c.ServiceContext == nil || c.ServiceContext.Err() != nil {
		return nil, fmt.Errorf("星座尚未就绪或正在停止")
	}
	if c.resources.traffic != nil {
		return c.resources.traffic, nil
	}
	labels := map[string]string{}
	for _, station := range c.GroundStations {
		labels[station.ContainerName] = station.RealName
	}
	nodes := []trafficviz.Node{}
	for _, group := range [][]*node.AbstractNode{c.SatelliteAbstractNodes, c.GroundStationAbstractNodes} {
		for _, abstract := range group {
			n, err := abstract.GetNormalNodeFromAbstractNode()
			if err != nil {
				return nil, err
			}
			if n.Pid <= 0 || n.Config == nil {
				return nil, fmt.Errorf("%s 未运行", n.ContainerName)
			}
			port, err := nodeconfig.TrafficControlPort(n.Config)
			if err != nil {
				return nil, err
			}
			label, station := labels[n.ContainerName]
			nodes = append(nodes, trafficviz.Node{Name: n.ContainerName, Label: label, PID: n.Pid, Port: port, Endpoint: station,
				LiR:        n.Config.Node["enable_lir"] == "true" && n.Config.Node["lir_dynamic"] == "true",
				DynamicLiR: n.Config.Node["lir_dynamic"] == "true", GraphID: int(abstract.ID() + 1),
				IPv6: n.Config.Node["enable_frr"] == "true" && (n.Config.Node["ospf_version"] == "ospfv3" || n.Config.Node["ospf_version"] == "dual"), SRv6: n.Config.Node["enable_srv6"] == "true"})
		}
	}
	c.resources.traffic = trafficviz.New(c.ServiceContext, configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress, nodes, c.trafficLinks)
	return c.resources.traffic, nil
}

func (c *Constellation) trafficLinks() []trafficviz.Link {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	result := []trafficviz.Link{}
	appendLink := func(kind string, l *link.AbstractLink) {
		if l.SourceInterface == nil || l.TargetInterface == nil {
			return
		}
		result = append(result, trafficviz.Link{
			Key:    fmt.Sprintf("%s:%d:%s:%s", kind, l.Id, l.SourceContainerName, l.TargetContainerName),
			Source: l.SourceContainerName, Target: l.TargetContainerName,
			SourceInterface: l.SourceInterface.IfName, TargetInterface: l.TargetInterface.IfName,
		})
	}
	for _, l := range c.AllSatelliteLinks {
		if !c.islAvailableLocked(l) {
			continue
		}
		appendLink("isl", l)
	}
	for _, l := range c.AllGroundSatelliteLinks {
		if l.Status {
			appendLink("gsl", l)
		}
	}
	return result
}
