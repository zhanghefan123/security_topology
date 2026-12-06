package create_apis

import (
	"context"
	"time"

	"github.com/docker/docker/api/types/container"
	docker "github.com/docker/docker/client"
	"zhanghefan123/security_topology/api/container_api/timing"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// Keep the Docker API timing separate from configuration preparation and writes.
func createContainer(ctx context.Context, client *docker.Client, config *container.Config, hostConfig *container.HostConfig, name string) (container.CreateResponse, error) {
	started := time.Now()
	response, err := client.ContainerCreate(ctx, config, hostConfig, nil, nil, name)
	timing.Record(name, "create", started, err)
	return response, err
}

func writeNodeConfig(nodeDir string, config *nodeconfig.Config) error {
	started := time.Now()
	err := nodeconfig.Write(nodeDir, config)
	name := nodeDir
	if config != nil && config.Node["container_name"] != "" {
		name = config.Node["container_name"]
	}
	timing.Record(name, "config_write", started, err)
	return err
}
