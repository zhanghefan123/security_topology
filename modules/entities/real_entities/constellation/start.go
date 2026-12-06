package constellation

import (
	"context"
	"fmt"

	"zhanghefan123/security_topology/api/container_api"
	"zhanghefan123/security_topology/api/link_api"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/lifecycle/steps"
)

const (
	PrepareNetworkStartup        = "PrepareNetworkStartup"
	CheckNodeProcesses           = "CheckNodeProcesses"
	PublishNetworkReady          = "PublishNetworkReady"
	WaitNodeServices             = "WaitNodeServices"
	GenerateSatelliteLinks       = "GenerateSatelliteLinks"
	StartSatelliteContainers     = "StartSatelliteContainers"
	StartGroundStationContainers = "StartGroundStationContainers"
	SetVethNameSpaces            = "SetVethNameSpaces"
	StartEtcdService             = "StartEtcdService"
	WaitEtcdReady                = "WaitEtcdReady"
	StoreToEtcd                  = "StoreToEtcd"
	CreateServiceContext         = "CreateServiceContext"
	InitializeISLVisibility      = "InitializeISLVisibility"
	StartSRv6Routing             = "StartSRv6Routing"
	StartLiRRouting              = "StartLiRRouting"
	StartPositionService         = "StartPositionService"
	StartUpdateDelayService      = "StartUpdateDelayService"
)

func (c *Constellation) Start() error {
	// Every constellation needs current geometry, even with polar switching and
	// tc delay updates disabled. Frozen simulations publish stationary frames.
	enableLiR := configs.TopConfiguration.StartTopologyParams.ConstellationConfig.LiREnabled

	startSteps := []steps.Step{
		{Name: PrepareNetworkStartup, Enabled: true, Run: c.prepareNetworkStartup},
		{Name: GenerateSatelliteLinks, Enabled: true, Run: c.GenerateSatelliteVethPairs},
		{Name: StartSatelliteContainers, Enabled: true, Run: c.StartSatelliteContainers},
		{Name: StartGroundStationContainers, Enabled: true, Run: c.StartGroundStationContainers},
		// 容器启动后才能设置 veth 命名空间。
		{Name: CheckNodeProcesses, Enabled: true, Run: c.checkNodeProcesses},
		{Name: SetVethNameSpaces, Enabled: true, Run: c.SetVethNamespaces},
		// Release initial ISLs before any visibility controller can administratively disable them.
		// Ground-station GSLs are deliberately absent from this barrier.
		{Name: PublishNetworkReady, Enabled: true, Run: c.publishNetworkReady},
		{Name: WaitNodeServices, Enabled: true, Run: c.waitNodeServices},
		{Name: StartEtcdService, Enabled: true, Run: c.StartEtcdService},
		{Name: WaitEtcdReady, Enabled: true, Run: c.WaitEtcdReady},
		// 初始数据全部提交后再启动消费者。
		{Name: StoreToEtcd, Enabled: true, Run: c.StoreToEtcd},
		{Name: CreateServiceContext, Enabled: true, Run: c.CreateServiceContext},
		{Name: InitializeISLVisibility, Enabled: true, Run: c.InitializeISLVisibility},
		{Name: StartSRv6Routing, Enabled: configs.TopConfiguration.StartTopologyParams.NetworkConfig.UsesControllerSRv6(), Run: c.StartSRv6Routing},
		{Name: StartLiRRouting, Enabled: enableLiR, Run: c.StartLiRRouting},
		{Name: StartPositionService, Enabled: true, Run: c.StartPositionService},
		{Name: StartUpdateDelayService, Enabled: true, Run: c.StartUpdateDelayService},
	}
	err := c.runSteps("start", startSteps)
	if err != nil {
		return c.startupFailure(fmt.Errorf("constellation start error: %w", err))
	}
	return nil
}

func (c *Constellation) GenerateSatelliteVethPairs() error {
	if _, ok := c.systemStartSteps[GenerateSatelliteLinks]; ok {
		constellationLogger.Infof("GenerateSatelliteVethPairs is already running")
		return nil
	}
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.LinkSetup
	if err := link_api.GenerateVethPairs(context.Background(), c.AllSatelliteLinks, settings, c.rememberLink); err != nil {
		return err
	}
	c.systemStartSteps[GenerateSatelliteLinks] = struct{}{}
	return nil
}

func (c *Constellation) StartSatelliteContainers() error {
	if _, ok := c.systemStartSteps[StartSatelliteContainers]; ok {
		constellationLogger.Infof("StartSatelliteContainers is already running")
		return nil
	}
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.ContainerStart
	if err := container_api.StartContainers(context.Background(), "start satellite containers", c.client, c.SatelliteAbstractNodes, settings); err != nil {
		return err
	}
	c.systemStartSteps[StartSatelliteContainers] = struct{}{}
	return nil
}

func (c *Constellation) StartGroundStationContainers() error {
	if _, ok := c.systemStartSteps[StartGroundStationContainers]; ok {
		constellationLogger.Infof("StartGroundStationContainers is already running")
		return nil
	}
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.ContainerStart
	if err := container_api.StartContainers(context.Background(), "start ground station containers", c.client, c.GroundStationAbstractNodes, settings); err != nil {
		return err
	}
	c.systemStartSteps[StartGroundStationContainers] = struct{}{}
	return nil
}

func (c *Constellation) SetVethNamespaces() error {
	if _, ok := c.systemStartSteps[SetVethNameSpaces]; ok {
		constellationLogger.Infof("SetVethNameSpaces is already running")
		return nil
	}
	settings := configs.TopConfiguration.StartTopologyParams.ServicesConfig.LinkSetup
	if err := link_api.SetVethNamespaces(context.Background(), c.SatelliteAbstractNodes, settings); err != nil {
		return err
	}
	c.systemStartSteps[SetVethNameSpaces] = struct{}{}
	return nil
}
