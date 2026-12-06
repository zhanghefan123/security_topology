package container_api

import (
	"context"
	"fmt"
	dockerTypes "github.com/docker/docker/api/types"
	docker "github.com/docker/docker/client"
	"time"
	"zhanghefan123/security_topology/api/container_api/timing"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/types"
)

// StartContainer 启动容器
func StartContainer(ctx context.Context, client *docker.Client, node *node.AbstractNode) error {
	// 1. 从抽象节点之中进行普通节点的获取
	var err error = nil
	normalNode, err := node.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("get normal node from abstract node err: %w", err)
	}

	// 2. 判断节点状态
	if normalNode.Status != types.NetworkNodeStatus_Created {
		return fmt.Errorf("not in created state, cannot start")
	}

	// 3. 启动容器；此接口返回不代表容器内业务服务已就绪。
	containerId := normalNode.ContainerId
	started := time.Now()
	err = client.ContainerStart(ctx,
		containerId,
		dockerTypes.ContainerStartOptions{})
	timing.Record(normalNode.ContainerName, "start", started, err)
	if err != nil {
		return fmt.Errorf("start container err: %w", err)
	}

	// 4. 进行信息的获取
	started = time.Now()
	info, err := client.ContainerInspect(
		ctx,
		normalNode.ContainerId,
	)
	timing.Record(normalNode.ContainerName, "inspect", started, err)
	if err != nil {
		return fmt.Errorf("inspect container %s: %w", normalNode.ContainerName, err)
	}
	if err := validateContainerProcess(normalNode, info); err != nil {
		return err
	}
	normalNode.Pid = info.State.Pid

	if info.NetworkSettings != nil {
		if network, exists := info.NetworkSettings.Networks["bridge"]; exists && network != nil {
			normalNode.DockerZeroNetworkAddress = network.IPAddress
		}
	}

	// 5. 进行状态的转换
	normalNode.Status = types.NetworkNodeStatus_Started

	return nil
}
