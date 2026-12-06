package create_apis

import (
	"context"
	docker "github.com/docker/docker/client"
	"zhanghefan123/security_topology/modules/entities/real_entities/ground_station"
)

// CreateGroundStation 保留物理节点身份，运行统一 Python 镜像。
func CreateGroundStation(ctx context.Context, client *docker.Client, groundStation *ground_station.GroundStation) error {
	return createUnifiedNode(ctx, client, groundStation.NormalNode, "ground_station")
}
