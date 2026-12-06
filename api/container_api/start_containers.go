package container_api

import (
	"context"
	"fmt"
	"zhanghefan123/security_topology/api/multithread"

	docker "github.com/docker/docker/client"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/services/http_server/params/services"
)

// StartContainers bounds the complete per-node create/start/inspect sequence.
// Failures stop dispatch; in-flight Docker calls finish before rollback begins.
// Link operations share the scheduler but have independent concurrency settings.
func StartContainers(ctx context.Context, description string, client *docker.Client, nodes []*node.AbstractNode, settings services.ContainerStartConfig) error {
	limit, err := settings.ConcurrencyLimit()
	if err != nil {
		return err
	}
	return multithread.RunBounded(ctx, description, func(ctx context.Context, abstract *node.AbstractNode) error {
		return createAndStartContainer(ctx, client, abstract)
	}, nodes, multithread.Options{Concurrency: limit, FailurePolicy: multithread.StopOnError}, logger.GetLogger("CONTAINER"))
}

func createAndStartContainer(ctx context.Context, client *docker.Client, abstract *node.AbstractNode) error {
	if abstract == nil {
		return fmt.Errorf("cannot start a nil node")
	}
	normal, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return err
	}
	if err := CreateContainer(ctx, client, &ContainerCreateParameter{AbstractNode: abstract}); err != nil {
		return fmt.Errorf("create %s: %w", normal.ContainerName, err)
	}
	if err := StartContainer(ctx, client, abstract); err != nil {
		return fmt.Errorf("start %s: %w", normal.ContainerName, err)
	}
	return nil
}
