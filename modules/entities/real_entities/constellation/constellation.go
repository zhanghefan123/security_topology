package constellation

import (
	"context"
	"sync"
	"time"

	docker "github.com/docker/docker/client"
	"go.etcd.io/etcd/client/v3"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/builder"
	"zhanghefan123/security_topology/modules/entities/real_entities/position_info"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/logger"
)

var (
	ConstellationInstance *Constellation
	constellationLogger   = logger.GetLogger(logger.ModuleConstellation)
)

// Constellation 星座
type Constellation struct {
	*builder.State // logical topology; lifecycle owns all runtime mutations
	stateMu        sync.RWMutex
	resources      runtimeResources
	visibility     visibilityState
	client         *docker.Client   // 用来创建、停止、开启容器的客户端
	EtcdClient     *clientv3.Client // etcd client 用于存取监听键值对
	startTime      time.Time        // 星座的启动时间

	ContainerNameToPosition map[string]*position_info.Position // 所有节点的位置

	systemInitSteps  map[string]struct{} // 系统初始化步骤
	systemStartSteps map[string]struct{} // 系统启动步骤

	ServiceContext context.Context // 服务上下文

	// Progress 启动/销毁进度回调，由上层在调用 Init/Start/Remove 前注入。
	Progress func(step string, index, total int)
}

// NewConstellation 创建一个新的星座实例
func NewConstellation(client *docker.Client, etcdClient *clientv3.Client, startTime time.Time, parameters *Parameters) *Constellation {
	cfg := configs.TopConfiguration.StartTopologyParams.ConstellationConfig.SatelliteConfig
	c := &Constellation{
		State: builder.NewState(parameters, &SatelliteParameters{
			SatelliteType:    types.NormalizeNodeType(types.NetworkNodeType(cfg.Type)),
			SatelliteRPCPort: cfg.RPCPort, SatelliteP2PPort: cfg.P2PPort}),
		client: client, EtcdClient: etcdClient, startTime: startTime,
		resources:               runtimeResources{createdLinks: map[string]struct{}{}},
		ContainerNameToPosition: map[string]*position_info.Position{},
		systemInitSteps:         map[string]struct{}{}, systemStartSteps: map[string]struct{}{},
	}
	constellationLogger.Infof("create new constellation")
	return c
}
