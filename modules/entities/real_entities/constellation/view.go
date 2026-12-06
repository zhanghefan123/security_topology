package constellation

import (
	"context"
	"fmt"
	"net"

	"github.com/kr/pretty"

	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/position_info"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/nodeinspect"
)

// Copy data under a read lock; JSON serialization must not share a mutable map
// with the background etcd watchers.
func (c *Constellation) RuntimeSnapshot() (map[string]position_info.Position, map[int][]string, map[int][]string) {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	positions := make(map[string]position_info.Position, len(c.ContainerNameToPosition))
	for name, position := range c.ContainerNameToPosition {
		if position != nil {
			positions[name] = *position
		}
	}
	isls := make(map[int][]string)
	for _, link := range c.AllSatelliteLinks {
		if !c.islAvailableLocked(link) {
			continue
		}
		if c.ContainerNameToPosition[link.SourceContainerName] == nil || c.ContainerNameToPosition[link.TargetContainerName] == nil {
			continue
		}
		kind := "inter_orbit"
		if link.Type == types.NetworkLinkType_IntraOrbitSatelliteLink {
			kind = "intra_orbit"
		}
		isls[link.Id] = []string{link.SourceContainerName, link.TargetContainerName, kind}
	}
	gsls := make(map[int][]string)
	for _, link := range c.AllGroundSatelliteLinks {
		if link.Status && c.ContainerNameToPosition[link.SourceContainerName] != nil && c.ContainerNameToPosition[link.TargetContainerName] != nil {
			gsls[link.Id] = []string{link.SourceContainerName, link.TargetContainerName}
		}
	}
	return positions, isls, gsls
}

func (c *Constellation) rememberLink(name string) {
	c.stateMu.Lock()
	c.resources.createdLinks[name] = struct{}{}
	c.stateMu.Unlock()
}

// NodeContainerID resolves only satellites and ground stations owned by this
// constellation. Callers hold the simulation lifecycle lock while using the ID.
func (c *Constellation) NodeContainerID(name string) (string, bool) {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	for _, group := range [][]*node.AbstractNode{c.SatelliteAbstractNodes, c.GroundStationAbstractNodes} {
		for _, abstract := range group {
			if abstract == nil {
				continue
			}
			normal, err := abstract.GetNormalNodeFromAbstractNode()
			if err == nil && normal != nil && normal.ContainerName == name {
				return normal.ContainerId, true
			}
		}
	}
	return "", false
}

func (c *Constellation) NodeDetails(ctx context.Context, name string) (*nodeinspect.Snapshot, error) {
	id, managed := c.NodeContainerID(name)
	if !managed {
		return nil, fmt.Errorf("node is not managed by this constellation")
	}
	if id == "" {
		return nil, fmt.Errorf("node container has not been created or has been removed")
	}
	paths := []string{fmt.Sprintf("/configuration/%s/%s", name, nodeconfig.FileName)}
	return nodeinspect.Read(ctx, c.client, id, paths)
}

// GetContainerNameToAddressMapping 获取容器名到地址的映射
func (c *Constellation) GetContainerNameToAddressMapping() (map[string][]string, error) {
	addressMapping := make(map[string][]string)
	allAbstractNodes := append(c.SatelliteAbstractNodes, c.GroundStationAbstractNodes...)
	for _, abstractNode := range allAbstractNodes {
		normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return nil, fmt.Errorf("GetContainerNameToAddressMapping Error: %v", err)
		}
		ip, _, _ := net.ParseCIDR(normalNode.Interfaces[0].SourceIpv4Addr)
		ipv6, _, _ := net.ParseCIDR(normalNode.Interfaces[0].SourceIpv6Addr)
		addressMapping[normalNode.ContainerName] = []string{ip.String(), ipv6.String()}
	}
	return addressMapping, nil
}

// GetContainerNameToGraphIdMapping 获取容器名到 id 的映射
func (c *Constellation) GetContainerNameToGraphIdMapping() (map[string]int, error) {
	idMapping := make(map[string]int)
	allAbstractNodes := append(c.SatelliteAbstractNodes, c.GroundStationAbstractNodes...)
	for _, abstractNode := range allAbstractNodes {
		normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return nil, fmt.Errorf("GetContainerNameToGraphIdMapping Error: %v", err)
		}
		idMapping[normalNode.ContainerName] = int(abstractNode.Node.ID() + 1)
	}
	return idMapping, nil
}

type PrintType int32

const (
	PrintType_Satellites PrintType = 0
	PrintType_Links      PrintType = 1
)

// Print 进行星座之中的卫星或者链路的打印
func (c *Constellation) Print(printType PrintType) {
	if printType == PrintType_Satellites {
		for _, satellite := range c.Satellites {
			constellationLogger.Debugf("%s", pretty.Sprint(satellite))
		}
	} else if printType == PrintType_Links {
		allLinks := c.AllSatelliteLinks
		for _, link := range allLinks {
			prettyOutput := pretty.Sprint(link)
			constellationLogger.Debugf(prettyOutput)
		}
	}
}
