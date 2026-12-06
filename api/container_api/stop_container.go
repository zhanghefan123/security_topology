package container_api

import (
	"context"
	"fmt"
	"github.com/docker/docker/api/types/container"
	docker "github.com/docker/docker/client"
	"github.com/docker/docker/errdefs"
	"time"
	"zhanghefan123/security_topology/api/container_api/timing"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/logger"
)

// StopContainer is idempotent and retains resource identity on failure for retry.
func StopContainer(ctx context.Context, client *docker.Client, abstract *node.AbstractNode) error {
	if abstract == nil {
		return fmt.Errorf("cannot stop a nil node")
	}
	normal, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("stop node type %v: %w", abstract.Type, err)
	}
	if normal == nil {
		return fmt.Errorf("stop node type %v: missing normal node", abstract.Type)
	}
	if normal.ContainerId == "" {
		normal.Status = types.NetworkNodeStatus_Logic
		normal.Pid = 0
		logger.GetLogger("CONTAINER").WithField("node", normal.ContainerName).Debug("container already absent")
		return nil
	}
	if normal.Status == types.NetworkNodeStatus_STOPPED {
		logger.GetLogger("CONTAINER").WithField("node", normal.ContainerName).Debug("container already stopped")
		return nil
	}
	started := time.Now()
	err = client.ContainerStop(ctx, normal.ContainerId, container.StopOptions{})
	if errdefs.IsNotFound(err) {
		normal.ContainerId = ""
		normal.Pid = 0
		normal.Status = types.NetworkNodeStatus_Logic
		err = nil
	} else if err == nil || errdefs.IsNotModified(err) {
		normal.Status = types.NetworkNodeStatus_STOPPED
		normal.Pid = 0
		err = nil
	}
	timing.Record(normal.ContainerName, "stop", started, err)
	if err != nil {
		return fmt.Errorf("stop container %s (%s): %w", normal.ContainerName, normal.ContainerId, err)
	}
	return nil
}
