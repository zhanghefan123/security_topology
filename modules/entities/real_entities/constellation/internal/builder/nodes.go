package builder

import (
	"fmt"
	"strconv"

	"github.com/c-robinson/iplib/v2"

	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/geometry"
	"zhanghefan123/security_topology/modules/entities/real_entities/ground_station"
	"zhanghefan123/security_topology/modules/entities/real_entities/satellites"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/utils/network"
	tleutil "zhanghefan123/security_topology/utils/tle"
)

func (c *Builder) GenerateSatellites() error {
	if !types.IsSatellite(c.SatelliteType) {
		return fmt.Errorf("unsupported satellite type: %v", c.SatelliteType)
	}
	c.SatelliteType = types.NetworkNodeType_Satellite

	startYear, startDay := tleutil.GetYearAndDay(c.StartTime)
	firstLineTleTemplate := "1 %05dU 23666A   %02d%012.8f  .00000000  00000-0  00000-0 0 0000"
	secondLineTleTemplate := "2 %05d %8.4f %8.4f 0000011   0.0000 %8.4f %11.8f00000"
	if c.OrbitConfig == nil {
		c.OrbitConfig = geometry.DefaultOrbitConfig()
	}
	if err := c.OrbitConfig.Validate(); err != nil {
		return err
	}
	freq := c.OrbitConfig.MeanMotion()
	for orbitId := 0; orbitId < c.OrbitNumber; orbitId++ {
		raan := geometry.TLEAngle(c.OrbitConfig.RAANSpanDeg * float64(orbitId) / float64(c.OrbitNumber))
		for nodeId := c.SatellitePerOrbit * orbitId; nodeId < c.SatellitePerOrbit*(orbitId+1); nodeId++ {
			// 轨道内编号
			indexInOrbit := nodeId % c.SatellitePerOrbit
			// These are orbital angles, not geographical latitude/longitude.
			meanAnomaly := geometry.TLEAngle(5 + 360*float64(indexInOrbit)/float64(c.SatellitePerOrbit) + float64(orbitId)*c.OrbitConfig.PhaseOffsetDeg)
			// 获取 TLE
			firstLineTle := fmt.Sprintf(firstLineTleTemplate, nodeId+1, startYear, startDay)
			secondLineTle := fmt.Sprintf(secondLineTleTemplate, nodeId+1, c.OrbitConfig.InclinationDeg, raan, meanAnomaly, freq)
			if len(firstLineTle) != 68 || len(secondLineTle) != 68 {
				return fmt.Errorf("invalid generated TLE width for Satellite-%d", nodeId+1)
			}
			// 存储 TLE
			tle := make([]string, 2)
			tle[0] = firstLineTle + strconv.Itoa(tleutil.TleCheckSum(firstLineTle))
			tle[1] = secondLineTle + strconv.Itoa(tleutil.TleCheckSum(secondLineTle))
			satellite := satellites.NewSatellite(nodeId+1, orbitId, indexInOrbit, tle)
			c.Satellites = append(c.Satellites, satellite)
			abstract := node.NewAbstractNode(satellite.Type, satellite, c.ConstellationGraph)
			c.SatelliteAbstractNodes = append(c.SatelliteAbstractNodes, abstract)
		}
	}

	return nil
}

func (c *Builder) GenerateGroundStations() error {

	// 进行所有的地面站的遍历进行节点的添加
	// ------------------------------------------------------------------------------------------
	for index, groundStationParam := range c.Parameters.GroundStationsParams {
		// 进行地面站实例的创建
		groundStationInstance := ground_station.NewGroundStation(index+1,
			groundStationParam.Longitude,
			groundStationParam.Latitude,
			groundStationParam.Name)
		// 向地面站列表之中进行添加
		c.GroundStations = append(c.GroundStations, groundStationInstance)
		// 创建抽象节点
		groundStationAbstract := node.NewAbstractNode(groundStationInstance.Type, groundStationInstance, c.ConstellationGraph)
		// 将节点存放到 abstractNodes 之中
		c.GroundStationAbstractNodes = append(c.GroundStationAbstractNodes, groundStationAbstract)
	}
	// ------------------------------------------------------------------------------------------

	return nil
}

func (c *Builder) GenerateSubnets() error {
	var err error
	var ipv4Subnets []iplib.Net4
	var ipv6Subnets []iplib.Net6

	// 进行 ipv4 的子网的生成
	ipv4Subnets, err = network.GenerateIPv4Subnets(c.Network.BaseV4NetworkAddress)
	if err != nil {
		return fmt.Errorf("generate subnets: %w", err)
	}
	c.Ipv4SubNets = ipv4Subnets

	// 进行 ipv6 的子网的生成
	ipv6Subnets, err = network.GenerateIpv6Subnets(c.Network.BaseV6NetworkAddress)
	if err != nil {
		return fmt.Errorf("generate subnets: %w", err)
	}
	c.Ipv6SubNets = ipv6Subnets

	return nil
}
