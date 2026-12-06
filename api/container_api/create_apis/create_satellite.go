package create_apis

import (
	"context"
	docker "github.com/docker/docker/client"
	"zhanghefan123/security_topology/modules/entities/real_entities/satellites"
)

// CreateSatellite runs the shared Python image with the satellite role.
func CreateSatellite(ctx context.Context, client *docker.Client, satellite *satellites.Satellite) error {
	return createUnifiedNode(ctx, client, satellite.NormalNode, "satellite")
}
