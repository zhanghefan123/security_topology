package satellites

import (
	"fmt"

	"zhanghefan123/security_topology/api/etcd_api"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/entities/types"
	pbNode "zhanghefan123/security_topology/services/update/protobuf/node"
	"zhanghefan123/security_topology/utils/protobuf"
)

type Satellite struct {
	*normal_node.NormalNode
	OrbitId      int      // 轨道的编号
	IndexInOrbit int      // 轨道内的编号
	Tle          []string // TLE 位置信息
}

// NewSatellite 创建卫星
func NewSatellite(nodeId, orbitId, indexInOrbit int, tle []string) *Satellite {
	// 当前的类型
	nodeType := types.NetworkNodeType_Satellite
	// 创建卫星
	sat := &Satellite{
		NormalNode:   normal_node.NewNormalNode(nodeType, nodeId, fmt.Sprintf("%s-%d", types.NodeTypeName(nodeType), nodeId)),
		OrbitId:      orbitId,
		IndexInOrbit: indexInOrbit,
		Tle:          tle,
	}
	return sat
}

// EtcdEntry 编码卫星初始信息，由调用方统一批量提交。
func (satellite *Satellite) EtcdEntry() etcd_api.Entry {
	// 卫星的下一个接口索引就是第一个 gsl 接口索引
	nextGslIfIdx := satellite.Ifidx

	normalPbSatellite := &pbNode.Node{
		Type:           pbNode.NodeType_NODE_TYPE_SATELLITE,
		Id:             int32(satellite.Id),
		ContainerName:  satellite.ContainerName,
		Pid:            int32(satellite.Pid),
		Tle:            satellite.Tle,
		InterfaceDelay: make([]string, 0),
		IfIdx:          int32(nextGslIfIdx),
	}
	satelliteInBytes := protobuf.MustMarshal(normalPbSatellite)
	etcdSatellitesPrefix := configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig.EtcdPrefix.SatellitesPrefix
	satelliteKey := fmt.Sprintf("%s/%d", etcdSatellitesPrefix, satellite.Id)
	return etcd_api.Entry{Key: satelliteKey, Value: string(satelliteInBytes)}
}

func (satellite *Satellite) GetOrbitId() int {
	return satellite.OrbitId
}

func (satellite *Satellite) GetIndexInOrbit() int {
	return satellite.IndexInOrbit
}
