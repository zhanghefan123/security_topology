package constellation

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"zhanghefan123/security_topology/api/container_api"
	"zhanghefan123/security_topology/api/etcd_api"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/ground_station"
	"zhanghefan123/security_topology/modules/entities/real_entities/satellites"
	"zhanghefan123/security_topology/modules/entities/real_entities/services/etcd"
	"zhanghefan123/security_topology/modules/entities/real_entities/services/position"
	"zhanghefan123/security_topology/modules/entities/types"
)

func (c *Constellation) StartEtcdService() error {
	if _, ok := c.systemStartSteps[StartEtcdService]; ok {
		constellationLogger.Infof("StartEtcdService is already running")
		return nil
	}

	// 1. 解析配置
	etcdConfig := configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig
	clientPort := etcdConfig.ClientPort
	peerPort := etcdConfig.PeerPort
	dataDir := etcdConfig.DataDir
	etcdName := etcdConfig.EtcdName

	// 2. 根据配置创建节点
	etcdService := etcd.NewEtcdNode(types.NetworkNodeStatus_Logic, clientPort, peerPort, dataDir, etcdName)

	// 3. 配置
	c.resources.etcdService = etcdService

	// 4. 创建抽象节点
	c.resources.abstractEtcdService = node.NewAbstractNode(types.NetworkNodeType_EtcdService, c.resources.etcdService, nil)

	// 5. 进行容器的创建和启动
	containerCreateParameter := &container_api.ContainerCreateParameter{
		AbstractNode: c.resources.abstractEtcdService,
	}
	err := container_api.CreateContainer(context.Background(), c.client, containerCreateParameter)
	if err != nil {
		return fmt.Errorf("create etcd container failed, %s", err.Error())
	}
	err = container_api.StartContainer(context.Background(), c.client, c.resources.abstractEtcdService)
	if err != nil {
		return fmt.Errorf("start etcd container failed, %s", err.Error())
	}

	c.systemStartSteps[StartEtcdService] = struct{}{}
	constellationLogger.Infof("execute start etcd service")

	return nil
}

func (c *Constellation) CreateServiceContext() (err error) {
	if _, ok := c.systemStartSteps[CreateServiceContext]; ok {
		constellationLogger.Infof("CreateServiceContext is already running")
		return nil
	}
	c.ServiceContext, c.resources.cancel = context.WithCancel(context.Background())

	c.systemStartSteps[CreateServiceContext] = struct{}{}
	constellationLogger.Infof("execute create context")
	return nil
}

func (c *Constellation) StartPositionService() error {
	if _, ok := c.systemStartSteps[StartPositionService]; ok {
		constellationLogger.Infof("StartPositionService is already running")
		return nil
	}

	// 1. 解析配置
	etcdConfig := configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig // etcd 配置
	etcdListenAddr := configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress  // etcd 监听地址
	etcdClientPort := etcdConfig.ClientPort                                              // etcd 客户端口
	etcdISLsPrefix := etcdConfig.EtcdPrefix.ISLsPrefix                                   // etcd isl 的前缀
	etcdGSLsPrefix := etcdConfig.EtcdPrefix.GSLsPrefix                                   // etcd gsl 的前缀
	etcdSatellitesPrefix := etcdConfig.EtcdPrefix.SatellitesPrefix                       // etcd satellite 的前缀
	etcdGroundStationsPrefix := etcdConfig.EtcdPrefix.GroundStationsPrefix               // etcd GroundStations 的前缀
	// PyEphem interprets this timezone-free string as UTC, matching the TLE epoch.
	constellationStartTime := c.startTime.UTC().Format("2006|1|2|15|4|5")
	updateInterval := configs.TopConfiguration.StartTopologyParams.ServicesConfig.PositionUpdateConfig.Interval // 更新时间间隔

	// 2. 根据配置创建节点
	positionService := position.NewPositionService(types.NetworkNodeStatus_Logic,
		etcdListenAddr, etcdClientPort,
		etcdISLsPrefix, etcdGSLsPrefix, etcdSatellitesPrefix, etcdGroundStationsPrefix,
		constellationStartTime, updateInterval)

	// 3. 创建抽象节点
	c.resources.positionService = positionService

	c.resources.abstractPositionService = node.NewAbstractNode(types.NetworkNodeType_PositionService, positionService, nil)

	// 4. 进行容器的创建
	containerCreateParameter := &container_api.ContainerCreateParameter{
		AbstractNode: c.resources.abstractPositionService,
	}
	err := container_api.CreateContainer(context.Background(), c.client, containerCreateParameter)
	if err != nil {
		return fmt.Errorf("create position service failed, %s", err)
	}

	// 5. 进行容器的启动
	err = container_api.StartContainer(context.Background(), c.client, c.resources.abstractPositionService)
	if err != nil {
		return fmt.Errorf("start position service failed, %s", err)
	}

	// 6. 进行启动
	c.systemStartSteps[StartPositionService] = struct{}{}
	constellationLogger.Infof("execute start position service")

	return nil
}

// WaitEtcdReady keeps container readiness out of the data-write timeout and
// progress stage. A failed start remains eligible for the normal cleanup path.
func (c *Constellation) WaitEtcdReady() error {
	if _, ok := c.systemStartSteps[WaitEtcdReady]; ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := etcd_api.WaitReady(ctx, c.EtcdClient); err != nil {
		return err
	}
	c.systemStartSteps[WaitEtcdReady] = struct{}{}
	return nil
}

// StoreToEtcd publishes the initial metadata before any position service or
// watcher starts. Existing key names and protobuf values remain unchanged.
func (c *Constellation) StoreToEtcd() error {
	if _, ok := c.systemStartSteps[StoreToEtcd]; ok {
		return nil
	}
	prepareStarted := time.Now()
	entries := make([]etcd_api.Entry, 0, len(c.AllSatelliteLinks)+len(c.SatelliteAbstractNodes)+len(c.GroundStationAbstractNodes)+2)
	for _, satelliteLink := range c.AllSatelliteLinks {
		entries = append(entries, satelliteLink.EtcdEntry())
	}
	for _, abstract := range c.SatelliteAbstractNodes {
		satellite, ok := abstract.ActualNode.(*satellites.Satellite)
		if !ok || !types.IsSatellite(abstract.Type) {
			return fmt.Errorf("unsupported satellite entity")
		}
		entries = append(entries, satellite.EtcdEntry())
	}
	for _, abstract := range c.GroundStationAbstractNodes {
		station, ok := abstract.ActualNode.(*ground_station.GroundStation)
		if !ok || abstract.Type != types.NetworkNodeType_GroundStation {
			return fmt.Errorf("unsupported ground station entity")
		}
		entries = append(entries, station.EtcdEntry())
	}
	configuration := configs.TopConfiguration.StartTopologyParams
	entries = append(entries,
		etcd_api.Entry{Key: configuration.ConstellationConfig.TimeStepKey, Value: strconv.Itoa(c.TimeStep)},
		etcd_api.Entry{Key: configuration.ConstellationConfig.MinimumElevationAngleKey, Value: strconv.Itoa(c.MinimumElevationAngle)},
	)
	prepareElapsed := time.Since(prepareStarted)
	writeStarted := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	batches, err := etcd_api.PutBatches(ctx, c.EtcdClient, entries, configuration.ServicesConfig.EtcdConfig.WriteBatch)
	if err != nil {
		return fmt.Errorf("store constellation metadata: %w", err)
	}
	c.systemStartSteps[StoreToEtcd] = struct{}{}
	constellationLogger.Infof("etcd initial data stored records=%d batches=%d prepare_elapsed=%s write_elapsed=%s",
		len(entries), batches, prepareElapsed.Round(time.Millisecond), time.Since(writeStarted).Round(time.Millisecond))
	return nil
}
