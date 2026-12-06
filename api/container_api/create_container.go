package container_api

import (
	"context"
	"fmt"
	docker "github.com/docker/docker/client"
	"zhanghefan123/security_topology/api/container_api/create_apis"
	"zhanghefan123/security_topology/modules/entities/real_entities/ground_station"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/entities/real_entities/satellites"
	"zhanghefan123/security_topology/modules/entities/real_entities/services/etcd"
	"zhanghefan123/security_topology/modules/entities/real_entities/services/position"
	"zhanghefan123/security_topology/modules/entities/types"
)

// createFuncTemplate 创建函数模板
type createFuncTemplate func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error

// createFuncs 创建函数
var createFuncs = map[types.NetworkNodeType]createFuncTemplate{
	types.NetworkNodeType_Satellite: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateSatellite(ctx, client, param.AbstractNode.ActualNode.(*satellites.Satellite))
	},
	types.NetworkNodeType_GroundStation: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateGroundStation(ctx, client, param.AbstractNode.ActualNode.(*ground_station.GroundStation))
	},
	types.NetworkNodeType_EtcdService: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateEtcdNode(ctx, client, param.AbstractNode.ActualNode.(*etcd.EtcdNode))
	},
	types.NetworkNodeType_PositionService: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateRealTimePositionService(ctx, client, param.AbstractNode.ActualNode.(*position.PositionService))
	},
	types.NetworkNodeType_Router: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateRouter(ctx, client, param.AbstractNode.ActualNode.(*nodes.Router))
	},
	types.NetworkNodeType_ChainMakerNode: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateChainMakerNode(ctx, client, param.AbstractNode.ActualNode.(*nodes.ChainmakerNode), int(param.AbstractNode.Node.ID())+1)
	},
	types.NetworkNodeType_MaliciousNode: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateMaliciousNode(ctx, client, param.AbstractNode.ActualNode.(*nodes.MaliciousNode))
	},
	types.NetworkNodeType_FiscoBcosNode: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateFiscoBcosNode(ctx, client, param.AbstractNode.ActualNode.(*nodes.FiscoBcosNode), int(param.AbstractNode.Node.ID())+1)
	},
	types.NetworkNodeType_FabricPeerNode: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateFabricPeerNode(ctx, client, param.AbstractNode.ActualNode.(*nodes.FabricPeerNode), int(param.AbstractNode.Node.ID())+1)
	},
	types.NetworkNodeType_FabricOrderNode: func(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
		return create_apis.CreateFabricOrderNode(ctx, client, param.AbstractNode.ActualNode.(*nodes.FabricOrderNode), int(param.AbstractNode.Node.ID())+1)
	},
}

// CreateContainer 创建 container
func CreateContainer(ctx context.Context, client *docker.Client, param *ContainerCreateParameter) error {
	if createFunc, ok := createFuncs[types.NormalizeNodeType(param.AbstractNode.Type)]; ok {
		return createFunc(ctx, client, param)
	} else {
		return fmt.Errorf("create container error: unknown node type %v", param.AbstractNode.Type)
	}
}
