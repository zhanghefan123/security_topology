package node

import (
	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
)

// NodeRequest 标识当前拓扑或星座管理的节点，用于详情、历史监控和终端接口。
type NodeRequest struct {
	ContainerName string `json:"container_name"`
}

// 调用者必须持有生命周期锁；只查询当前模拟场景管理的节点。
func managedNodeContainerID(name string) (string, bool) {
	if instance := constellationentity.ConstellationInstance; instance != nil {
		return instance.NodeContainerID(name)
	}
	if instance := topologyentity.Instance; instance != nil {
		if abstract, ok := instance.AbstractNodesMap[name]; ok && abstract != nil {
			normal, err := abstract.GetNormalNodeFromAbstractNode()
			if err == nil && normal != nil {
				return normal.ContainerId, true
			}
		}
	}
	return "", false
}
