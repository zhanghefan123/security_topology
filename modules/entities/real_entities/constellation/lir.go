package constellation

import (
	"fmt"
	"net"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/controller/lir"
)

func (c *Constellation) PrepareLiR() error {
	p := configs.TopConfiguration.StartTopologyParams
	if p.PathValidationParams.SecPathMabConfig.Enabled {
		return fmt.Errorf("constellation LiR cannot enable SEC_PATH_MAB")
	}
	if len(c.SatelliteAbstractNodes)+len(c.GroundStationAbstractNodes) > 255 {
		return fmt.Errorf("constellation LiR supports at most 255 nodes")
	}
	count := p.PathValidationParams.BasicConfig.LiRSingleTimeEncodingCount
	if count != -1 && count <= 0 {
		return fmt.Errorf("LiR encoding count must be -1 or positive")
	}
	for _, abstract := range c.routingNodes() {
		if abstract.ID() < 0 || abstract.ID() >= 255 {
			return fmt.Errorf("LiR graph IDs must be 1..255")
		}
	}
	// 与业务接口地址隔离；禁止底层地址池覆盖保留的服务地址段。
	_, pool, err := net.ParseCIDR(p.NetworkConfig.BaseV4NetworkAddress)
	if err != nil {
		return err
	}
	for id := 1; id <= 255; id++ {
		if pool.Contains(net.ParseIP(fmt.Sprintf("198.19.0.%d", id))) {
			return fmt.Errorf("LiR reserves 198.19.0.0/24 for stable service addresses; choose another link address pool")
		}
	}
	return nil
}

func (c *Constellation) StartLiRRouting() error {
	if _, started := c.systemStartSteps[StartLiRRouting]; started {
		return nil
	}
	worker := &lir.Controller{Snapshot: c.routingLinkSnapshot, Log: func(message string) { constellationLogger.Infof("LiR: %s", message) }}
	worker.Endpoints = map[int]bool{}
	for _, station := range c.GroundStationAbstractNodes {
		worker.Endpoints[int(station.ID()+1)] = true
	}
	worker.Reencode = configs.TopConfiguration.StartTopologyParams.PathValidationParams.BasicConfig.LiRSingleTimeEncodingCount > 0
	for _, abstract := range c.routingNodes() {
		n, err := routingNode(abstract)
		if err != nil {
			return err
		}
		if n.ControlPort <= 0 || n.ControlPort > 65535 {
			return fmt.Errorf("%s: invalid LiR control port", n.Name)
		}
		worker.Nodes = append(worker.Nodes, n)
	}
	c.runRoutingController(worker)
	c.systemStartSteps[StartLiRRouting] = struct{}{}
	return nil
}
