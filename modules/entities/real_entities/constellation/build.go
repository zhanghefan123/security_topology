package constellation

import (
	"fmt"
	"strings"

	"zhanghefan123/security_topology/api/route"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/builder"
	"zhanghefan123/security_topology/utils/process"
)

func (c *Constellation) builder() *builder.Builder {
	cfg := configs.TopConfiguration.StartTopologyParams
	return &builder.Builder{State: c.State, StartTime: c.startTime,
		Network: cfg.NetworkConfig, Constellation: cfg.ConstellationConfig}
}

func (c *Constellation) buildOnce(name string, build func() error) error {
	if _, done := c.systemInitSteps[name]; done {
		return nil
	}
	if err := build(); err != nil {
		return err
	}
	c.systemInitSteps[name] = struct{}{}
	return nil
}

func (c *Constellation) GenerateSatellites() error {
	return c.buildOnce(GenerateSatellites, c.builder().GenerateSatellites)
}

func (c *Constellation) GenerateGroundStations() error {
	return c.buildOnce(GenerateGroundStations, c.builder().GenerateGroundStations)
}

func (c *Constellation) GenerateSubnets() error {
	return c.buildOnce(GenerateSubnets, c.builder().GenerateSubnets)
}

func (c *Constellation) GenerateGSLs() error {
	return c.buildOnce(GenerateGSLs, c.builder().GenerateGSLs)
}

func (c *Constellation) GenerateISLs() error {
	return c.buildOnce(GenerateISLs, c.builder().GenerateISLs)
}

func (c *Constellation) GenerateAddressMapping() error {
	if err := route.PopulateNodeBasics(c.routingNodes(), c.AllSatelliteLinksMap); err != nil {
		return err
	}
	c.systemInitSteps[GenerateAddressMapping] = struct{}{}
	return nil
}

func (c *Constellation) GeneratePortMapping() error {
	if _, ok := c.systemInitSteps[GeneratePortMapping]; ok {
		constellationLogger.Infof("already generate port mapping")
		return nil
	}

	c.systemInitSteps[GeneratePortMapping] = struct{}{}
	constellationLogger.Infof("generate port mapping")
	return nil
}

func (c *Constellation) GenerateFrrConfigurationFiles() error {
	if _, ok := c.systemInitSteps[GenerateFrrConfigurationFiles]; ok {
		constellationLogger.Infof("already generate frr configuration files")
		return nil
	}

	// 将两个切片进行拼接
	satelliteAndGroundStations := c.routingNodes()

	// 进行所有的遍历
	for index, abstractNode := range satelliteAndGroundStations {
		routerId := index + 1
		normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return fmt.Errorf("cannot convert abstract node to normal node")
		}
		ospfVersion := configs.TopConfiguration.StartTopologyParams.NetworkConfig.OspfVersion
		if err := normalNode.GenerateFrrConfig(routerId, ospfVersion); err != nil {
			return err
		}
	}

	c.systemInitSteps[GenerateFrrConfigurationFiles] = struct{}{}
	constellationLogger.Infof("generate frr configuration files")
	return nil
}

func (c *Constellation) CalculateAndWriteSegmentRoutes() error {
	if configs.TopConfiguration.StartTopologyParams.NetworkConfig.UsesControllerSRv6() {
		return c.WriteControllerSRv6Configuration()
	}
	if _, ok := c.systemInitSteps[CalculateAndWriteSegmentRoutes]; ok {
		constellationLogger.Infof("already calculate segment routes")
		return nil
	}

	for _, abstractNode := range c.SatelliteAbstractNodes {
		err := route.CalculateAndWriteSegmentRoute(abstractNode, &(c.AllSatelliteLinksMap), c.ConstellationGraph)
		if err != nil {
			return fmt.Errorf("calculate route failed: %w", err)
		}
	}

	c.systemInitSteps[CalculateAndWriteSegmentRoutes] = struct{}{}
	constellationLogger.Infof("calculate segment routes")
	return nil
}

func (c *Constellation) SetHostReceiveMemory() error {
	if _, ok := c.systemInitSteps[SetHostReceiveMemory]; ok {
		constellationLogger.Infof("already set host receive memory")
		return nil
	}

	err := process.Command("sysctl", strings.Split("-w net.core.rmem_max=167772160", " "))
	if err != nil {
		return fmt.Errorf("set host receive memory failed %w", err)
	}

	err = process.Command("sysctl", strings.Split("-w net.core.rmem_default=167772160", " "))
	if err != nil {
		return fmt.Errorf("set host receive memory failed %w", err)
	}

	c.systemInitSteps[SetHostReceiveMemory] = struct{}{}
	constellationLogger.Infof("set host receive memory")
	return nil
}
