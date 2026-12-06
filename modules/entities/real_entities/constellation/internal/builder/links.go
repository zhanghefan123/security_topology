package builder

import (
	"fmt"

	"zhanghefan123/security_topology/modules/entities/abstract_entities/intf"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/utils/network"
)

func (c *Builder) GenerateGSLs() error {

	// 主要逻辑
	// ------------------------------------------------------------
	// 进行所有的地面站的遍历
	currentISLsNum := len(c.AllSatelliteLinks)
	for _, groundStation := range c.GroundStations {
		linkType := types.NetworkLinkType_GroundSatelliteLink
		sourceNodeType := types.NetworkNodeType_GroundStation
		targetNodeType := c.SatelliteType
		groundAbstractNode := c.GroundStationAbstractNodes[groundStation.Id-1]
		ipv4SubNet := c.Ipv4SubNets[currentISLsNum+len(c.AllGroundSatelliteLinks)]
		ipv6SubNet := c.Ipv6SubNets[currentISLsNum+len(c.AllGroundSatelliteLinks)]
		groundStation.ConnectedIpv4SubnetList = append(groundStation.ConnectedIpv4SubnetList, ipv4SubNet.String())
		groundStation.ConnectedIpv6SubnetList = append(groundStation.ConnectedIpv6SubnetList, ipv6SubNet.String())
		groundIpv4Addr, satelliteIpv4Addr := network.GenerateTwoAddrsFromIpv4Subnet(ipv4SubNet) // 提取ipv4第一个和第二个地址
		groundIpv6Addr, satelliteIpv6Addr := network.GenerateTwoAddrsFromIpv6Subnet(ipv6SubNet)
		groundIfName := fmt.Sprintf("%s%d_idx%d", types.GetPrefix(groundStation.Type), groundStation.Id, groundStation.Ifidx)
		groundIntf := intf.NewNetworkInterface(groundStation.Ifidx, groundIfName, groundIpv4Addr, groundIpv6Addr, satelliteIpv4Addr, satelliteIpv6Addr, -1, nil) // 创建地面站接口
		groundStation.IfNameToInterfaceMap[groundIfName] = groundIntf
		groundStation.Interfaces = append(groundStation.Interfaces, groundIntf)
		// 注意下面的这个 link (targetNodeID, targetContainerName, sourceInterface, targetInterface, targetAbstractNode) 没有填充
		abstractGSL := link.NewAbstractLink(linkType,
			groundStation.Id, sourceNodeType, targetNodeType,
			groundStation.Id, -1,
			groundStation.ContainerName, "",
			groundIntf, &intf.NetworkInterface{},
			groundAbstractNode, nil,
			c.Constellation.GSLBandwidth,
			c.ConstellationGraph,
			ipv4SubNet,
			ipv6SubNet,
		)
		c.AllGroundSatelliteLinks = append(c.AllGroundSatelliteLinks, abstractGSL)
		c.AllGroundSatelliteLinksMap[groundStation.ContainerName] = abstractGSL
	}
	// ------------------------------------------------------------

	return nil
}

// GenerateISLs preserves the original order: each satellite's intra-orbit
// edge first, then its edge to the next orbit. IDs and subnet allocation follow
// that order; one/two-satellite orbits retain their self/duplicate guards.
func (c *Builder) GenerateISLs() error {
	for index, source := range c.Satellites {
		target := source.OrbitId*c.SatellitePerOrbit + (source.IndexInOrbit+1)%c.SatellitePerOrbit
		if source != c.Satellites[target] && (c.SatellitePerOrbit != 2 || source.IndexInOrbit == 0) {
			c.addISL(index, target, types.NetworkLinkType_IntraOrbitSatelliteLink)
		}
		nextOrbit := source.OrbitId + 1
		if nextOrbit < c.OrbitNumber {
			target = nextOrbit*c.SatellitePerOrbit + source.IndexInOrbit
			c.addISL(index, target, types.NetworkLinkType_InterOrbitSatelliteLink)
		}
	}
	return nil
}

// addISL is shared by intra-orbit and inter-orbit construction.
func (c *Builder) addISL(sourceIndex, targetIndex int, kind types.NetworkLinkType) {
	source, target := c.Satellites[sourceIndex], c.Satellites[targetIndex]
	index := len(c.AllSatelliteLinks)
	v4, v6 := c.Ipv4SubNets[index], c.Ipv6SubNets[index]
	source.ConnectedIpv4SubnetList = append(source.ConnectedIpv4SubnetList, v4.String())
	target.ConnectedIpv4SubnetList = append(target.ConnectedIpv4SubnetList, v4.String())
	source.ConnectedIpv6SubnetList = append(source.ConnectedIpv6SubnetList, v6.String())
	target.ConnectedIpv6SubnetList = append(target.ConnectedIpv6SubnetList, v6.String())
	sourceV4, targetV4 := network.GenerateTwoAddrsFromIpv4Subnet(v4)
	sourceV6, targetV6 := network.GenerateTwoAddrsFromIpv6Subnet(v6)
	nodeType := types.NetworkNodeType_Satellite
	sourceName := fmt.Sprintf("%s%d_idx%d", types.GetPrefix(nodeType), source.Id, source.Ifidx)
	targetName := fmt.Sprintf("%s%d_idx%d", types.GetPrefix(nodeType), target.Id, target.Ifidx)
	c.NetworkInterfaces++
	sourceInterface := intf.NewNetworkInterface(source.Ifidx, sourceName, sourceV4, sourceV6, targetV4, targetV6, c.NetworkInterfaces, nil)
	c.NetworkInterfaces++
	targetInterface := intf.NewNetworkInterface(target.Ifidx, targetName, targetV4, targetV6, sourceV4, sourceV6, c.NetworkInterfaces, nil)
	source.IfNameToInterfaceMap[sourceName] = sourceInterface
	source.Interfaces = append(source.Interfaces, sourceInterface)
	target.IfNameToInterfaceMap[targetName] = targetInterface
	target.Interfaces = append(target.Interfaces, targetInterface)
	edge := link.NewAbstractLink(kind, index+1, nodeType, nodeType,
		source.Id, target.Id, source.ContainerName, target.ContainerName,
		sourceInterface, targetInterface, c.SatelliteAbstractNodes[sourceIndex], c.SatelliteAbstractNodes[targetIndex],
		c.Constellation.ISLBandwidth, c.ConstellationGraph, v4, v6)
	source.Ifidx++
	target.Ifidx++
	c.AllSatelliteLinks = append(c.AllSatelliteLinks, edge)
	if c.AllSatelliteLinksMap[source.ContainerName] == nil {
		c.AllSatelliteLinksMap[source.ContainerName] = make(map[string]*link.AbstractLink)
	}
	c.AllSatelliteLinksMap[source.ContainerName][target.ContainerName] = edge
}
