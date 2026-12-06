package container_api

import (
	"context"
	"fmt"
	dockerTypes "github.com/docker/docker/api/types"
	docker "github.com/docker/docker/client"
	"github.com/docker/docker/errdefs"
	"time"
	"zhanghefan123/security_topology/api/container_api/timing"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/logger"
)

// RemoveContainer is idempotent and retains resource identity on failure for retry.
func RemoveContainer(ctx context.Context, client *docker.Client, abstract *node.AbstractNode) error {
	if abstract == nil {
		return fmt.Errorf("cannot remove a nil node")
	}
	normal, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("remove node type %v: %w", abstract.Type, err)
	}
	if normal == nil {
		return fmt.Errorf("remove node type %v: missing normal node", abstract.Type)
	}
	if normal.ContainerId == "" {
		normal.Status = types.NetworkNodeStatus_Logic
		normal.Pid = 0
		logger.GetLogger("CONTAINER").WithField("node", normal.ContainerName).Debug("container already absent")
		return nil
	}
	// Docker is authoritative: Created containers can also be removed.
	// Do not force-remove a running container if its stop operation failed.
	started := time.Now()
	err = client.ContainerRemove(ctx, normal.ContainerId, dockerTypes.ContainerRemoveOptions{})
	if err == nil || errdefs.IsNotFound(err) {
		normal.ContainerId = ""
		normal.Pid = 0
		normal.Status = types.NetworkNodeStatus_Logic
		err = nil
	}
	timing.Record(normal.ContainerName, "remove", started, err)
	if err != nil {
		return fmt.Errorf("remove container %s (%s): %w", normal.ContainerName, normal.ContainerId, err)
	}
	return nil
}
