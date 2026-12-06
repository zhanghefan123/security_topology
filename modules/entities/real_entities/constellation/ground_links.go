package constellation

import (
	"fmt"

	"go.etcd.io/etcd/client/v3"

	"zhanghefan123/security_topology/api/linux_tc_api"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/intf"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	posPbLink "zhanghefan123/security_topology/services/update/protobuf/link"
	"zhanghefan123/security_topology/utils/protobuf"
)

func establishNewGsl(c *Constellation, pbGSL *posPbLink.Link) {
	defer c.notifyRoutingControllersLocked()
	abstractSatellite := c.SatelliteAbstractNodes[pbGSL.TargetNodeId-1]
	satellite, err := abstractSatellite.GetNormalNodeFromAbstractNode()
	if err != nil {
		constellationLogger.Errorf("get ground-satellite link target: %v", err)
		return
	}
	groundStation := c.GroundStations[pbGSL.SourceNodeId-1]
	groundStation.ConnectedSatellite = satellite // 注意一定要进行设置
	abstractGSL := c.AllGroundSatelliteLinksMap[groundStation.ContainerName]

	// 更新 abstractGSL
	abstractGSL.TargetNodeId = satellite.Id
	abstractGSL.TargetContainerName = satellite.ContainerName
	abstractGSL.TargetNode = abstractSatellite

	// 创建 satellite interface 并更新 abstractGSL
	satelliteIfname := pbGSL.TargetIfaceName
	groundIface := groundStation.Interfaces[0]
	satelliteIface := intf.NewNetworkInterface(satellite.Ifidx, satelliteIfname,
		groundIface.TargetIpv4Addr, groundIface.TargetIpv6Addr,
		groundIface.SourceIpv4Addr, groundIface.SourceIpv6Addr,
		-1, nil)
	satellite.IfNameToInterfaceMap[satelliteIfname] = satelliteIface
	abstractGSL.TargetInterface = satelliteIface

	// 进行 veth pair 生成以及命名空间设置, 地址分配
	err = abstractGSL.GenerateVethPair()
	if err != nil {
		fmt.Printf("error in generate gsl veth pair %v\n", err)
		groundStation.ConnectedSatellite = nil
		abstractGSL.Status = false
		return
	}
	c.resources.createdLinks[abstractGSL.SourceInterface.IfName] = struct{}{}
	// step 2 设置 veth 命名空间以及addr
	if err = abstractGSL.SetVethNamespaceAndAddr(); err != nil {
		abstractGSL.Status = false
		constellationLogger.Errorf("configure ground-satellite link: %v", err)
		return
	}
	abstractGSL.Status = true
}

func removeOldGsl(c *Constellation, pbGSL *posPbLink.Link) bool {
	defer c.notifyRoutingControllersLocked()
	groundStation := c.GroundStations[pbGSL.SourceNodeId-1]
	satellite := groundStation.ConnectedSatellite
	abstractGSL := c.AllGroundSatelliteLinksMap[groundStation.ContainerName]
	if abstractGSL == nil {
		return false
	}
	if err := abstractGSL.RemoveVethPair(); err != nil {
		constellationLogger.Warnf("remove ground-satellite link: %v", err)
		abstractGSL.Status = false
		return false
	}
	if satellite != nil && abstractGSL.TargetInterface != nil {
		delete(satellite.IfNameToInterfaceMap, abstractGSL.TargetInterface.IfName)
	}
	groundStation.ConnectedSatellite = nil
	abstractGSL.Status = false
	return true
}

func removeOldGslAndEstablishNewGsl(c *Constellation, pbGSL *posPbLink.Link) {
	if removeOldGsl(c, pbGSL) {
		establishNewGsl(c, pbGSL)
	}
}

func handleGSLUpdate(c *Constellation) {
	// 创建一个监听键值对更新事件的 channel
	watchChan := c.EtcdClient.Watch(
		c.ServiceContext,
		configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig.EtcdPrefix.GSLsPrefix,
		clientv3.WithPrefix(),
	)
	for response := range watchChan {
		for _, event := range response.Events {
			func() {
				c.stateMu.Lock()
				defer c.stateMu.Unlock()
				if c.ServiceContext.Err() != nil {
					return
				}
				// 创建 protobuf Node
				pbGSL := &posPbLink.Link{}
				// 将 etcd 的值进行反序列化, 反序列化获取的才是对的
				protobuf.MustUnmarshal(event.Kv.Value, pbGSL)
				// linkId
				linkId := pbGSL.Id
				// 存储链路的延迟
				interfaceDelay := pbGSL.Delay
				if pbGSL.SourceNodeId <= 0 || int(pbGSL.SourceNodeId) > len(c.GroundStations) {
					return
				}
				if linkId != -1 && (pbGSL.TargetNodeId <= 0 || int(pbGSL.TargetNodeId) > len(c.SatelliteAbstractNodes)) {
					return
				}
				// 进行地面站的获取
				groundStation := c.GroundStations[pbGSL.SourceNodeId-1]
				// 进行卫星的获取
				var satellite *normal_node.NormalNode
				if linkId != -1 {
					var err error
					satellite, err = c.SatelliteAbstractNodes[pbGSL.TargetNodeId-1].GetNormalNodeFromAbstractNode()
					if err != nil {
						constellationLogger.Errorf("get ground-satellite link target: %v", err)
						return
					}
				}
				// 进行 abstractLink 的获取
				abstractGSL := c.AllGroundSatelliteLinksMap[groundStation.ContainerName]
				if abstractGSL == nil {
					return
				}
				// 判断是否地面站的连接卫星发生了变化,
				if linkId == -1 {
					abstractGSL.Status = false
					if groundStation.ConnectedSatellite != nil {
						removeOldGsl(c, pbGSL)
					}
					return
				} else if groundStation.ConnectedSatellite == nil {
					// 如果为空, 直接建立一条新的连接
					establishNewGsl(c, pbGSL)
				} else if groundStation.ConnectedSatellite.ContainerName != satellite.ContainerName || !abstractGSL.Status {
					removeOldGslAndEstablishNewGsl(c, pbGSL)
				}

				// 进行延迟的设置
				interfaces := make([]string, 1)
				interfaceDelays := make([]float64, 1)
				interfaces[0] = groundStation.Interfaces[0].IfName
				interfaceDelays[0] = float64(interfaceDelay)
				if configs.TopConfiguration.StartTopologyParams.ServicesConfig.DelayUpdateConfig.Enabled {
					_ = linux_tc_api.SetInterfacesDelay(groundStation.Pid, interfaces, interfaceDelays)
				}
			}()
		}
	}
}
