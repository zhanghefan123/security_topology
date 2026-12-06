package constellation

import (
	"fmt"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/lifecycle/steps"
)

const (
	SetHostReceiveMemory           = "SetHostReceiveMemory"   // 设置接收缓冲区
	GenerateSatellites             = "GenerateSatellites"     // 生成卫星
	GenerateGroundStations         = "GenerateGroundStations" // 生成地面站
	GenerateSubnets                = "GenerateIPv4Subnets"    // 创建子网
	GenerateISLs                   = "GenerateISLs"           // 生成星间链路
	GenerateGSLs                   = "GenerateGSLs"           // 生成星地链路
	PrepareSRv6Routing             = "PrepareSRv6Routing"
	PrepareLiR                     = "PrepareLiR"
	GenerateAddressMapping         = "GenerateAddressMapping"         // 生成容器名 -> 地址的映射
	GeneratePortMapping            = "GeneratePortMapping"            // 生成容器名 -> 端口的映射
	GenerateFrrConfigurationFiles  = "GenerateFrrConfigurationFiles"  // 生成 frr 配置
	CalculateAndWriteSegmentRoutes = "CalculateAndWriteSegmentRoutes" // 进行段路由的计算
)

func (c *Constellation) Init() error {

	enableSRv6 := configs.TopConfiguration.StartTopologyParams.NetworkConfig.EnableSRv6

	initSteps := []steps.Step{
		{Name: SetHostReceiveMemory, Enabled: false, Run: c.SetHostReceiveMemory},
		{Name: GenerateSatellites, Enabled: true, Run: c.GenerateSatellites},
		{Name: GenerateGroundStations, Enabled: true, Run: c.GenerateGroundStations},
		{Name: GenerateSubnets, Enabled: true, Run: c.GenerateSubnets},
		{Name: GenerateISLs, Enabled: true, Run: c.GenerateISLs},
		{Name: GenerateGSLs, Enabled: true, Run: c.GenerateGSLs},
		{Name: PrepareSRv6Routing, Enabled: configs.TopConfiguration.StartTopologyParams.NetworkConfig.UsesControllerSRv6(), Run: c.PrepareSRv6Routing},
		{Name: GenerateFrrConfigurationFiles, Enabled: configs.TopConfiguration.StartTopologyParams.NetworkConfig.EnableFrr, Run: c.GenerateFrrConfigurationFiles},
		{Name: PrepareLiR, Enabled: configs.TopConfiguration.StartTopologyParams.ConstellationConfig.LiREnabled, Run: c.PrepareLiR},
		{Name: GenerateAddressMapping, Enabled: true, Run: c.GenerateAddressMapping},
		{Name: GeneratePortMapping, Enabled: true, Run: c.GeneratePortMapping},
		{Name: CalculateAndWriteSegmentRoutes, Enabled: enableSRv6, Run: c.CalculateAndWriteSegmentRoutes},
	}
	err := c.runSteps("init", initSteps)
	if err != nil {
		// 所有的错误都添加了完整的上下文信息并在这里进行打印
		return fmt.Errorf("constellation init failed %w", err)
	}
	return nil
}
