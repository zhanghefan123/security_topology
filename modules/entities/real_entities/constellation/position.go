package constellation

import (
	"fmt"
	"time"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/positionwatch"
	"zhanghefan123/security_topology/modules/entities/real_entities/position_info"
	"zhanghefan123/security_topology/modules/entities/types"
)

func (c *Constellation) StartUpdateDelayService() error {
	if _, ok := c.systemStartSteps[StartUpdateDelayService]; ok {
		constellationLogger.Infof("StartUpdateDelayService is already running")
		return nil
	}

	// 进行连接|位置|延迟的更新
	ConnectionPositionAndDelay(c)
	deadline := time.NewTimer(max(30*time.Second, 3*time.Duration(configs.TopConfiguration.StartTopologyParams.ServicesConfig.PositionUpdateConfig.Interval)*time.Second))
	defer deadline.Stop()
	select {
	case <-c.visibility.ready:
	case <-c.ServiceContext.Done():
		return c.ServiceContext.Err()
	case <-deadline.C:
		return fmt.Errorf("未收到完整卫星位置快照，请更新 realtime_position 镜像并检查位置服务日志")
	}

	c.systemStartSteps[StartUpdateDelayService] = struct{}{}
	constellationLogger.Infof("execute update delay service")
	return nil
}

func ConnectionPositionAndDelay(c *Constellation) {
	c.stateMu.Lock()
	// step1: 将地面站的位置信息放到 ContainerNameToPosition
	for _, groundStation := range c.GroundStations {
		c.ContainerNameToPosition[groundStation.ContainerName] = &position_info.Position{
			NodeType:  types.NetworkNodeType_GroundStation.String(), // 节点类型
			Latitude:  float64(groundStation.Latitude),              // 纬度
			Longitude: float64(groundStation.Longitude),             // 经度
			Altitude:  0,                                            // 高度
		}
	}

	// step2: 进行 gsl 变化事件的监听
	c.stateMu.Unlock()
	c.resources.launch(func() { handleGSLUpdate(c) })

	// step3: 进行卫星变化事件的监听
	c.resources.launch(func() { handleSatellitesUpdate(c) })
}

func handleSatellitesUpdate(c *Constellation) {
	known := make(map[string]int, len(c.SatelliteAbstractNodes))
	for _, abstract := range c.SatelliteAbstractNodes {
		if n, err := abstract.GetNormalNodeFromAbstractNode(); err == nil {
			known[n.ContainerName] = n.Pid
		}
	}
	ready := false
	refresh := func() {
		c.stateMu.Lock()
		c.updateISLVisibilityLocked()
		c.stateMu.Unlock()
		c.applyISLVisibility()
	}
	watcher := positionwatch.Watcher{
		Client: c.EtcdClient,
		Key:    "/constellation-position-frame" + configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig.EtcdPrefix.SatellitesPrefix,
		Known:  known, Epoch: c.visibility.epoch, MaxAge: c.positionMaxAge(),
		NodeType: types.NodeTypeName(c.SatelliteType), Warnf: constellationLogger.Warnf,
		Refresh: refresh,
		Invalidate: func() {
			c.stateMu.Lock()
			c.visibility.frameAt = time.Time{}
			c.stateMu.Unlock()
		},
		Apply: func(stamp time.Time, positions map[string]*position_info.Position) {
			c.stateMu.Lock()
			if !stamp.After(c.visibility.frameAt) {
				c.stateMu.Unlock()
				return
			}
			for name, p := range positions {
				c.ContainerNameToPosition[name] = p
			}
			c.visibility.frameAt = stamp
			c.updateISLVisibilityLocked()
			c.stateMu.Unlock()
			if !ready {
				close(c.visibility.ready)
				ready = true
			}
			c.applyISLVisibility()
		},
	}
	watcher.Run(c.ServiceContext)
}
