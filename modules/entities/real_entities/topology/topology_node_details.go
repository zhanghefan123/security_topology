package topology

import (
	"context"
	"fmt"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/nodeinspect"
)

func (t *Topology) NodeDetails(ctx context.Context, name string) (*nodeinspect.Snapshot, error) {
	abstract, ok := t.AbstractNodesMap[name]
	if !ok {
		return nil, fmt.Errorf("node is not managed by this topology")
	}
	normal, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return nil, err
	}
	if normal.ContainerId == "" {
		return nil, fmt.Errorf("node container has not been created or has been removed")
	}
	paths := []string{fmt.Sprintf("/configuration/%s/%s", normal.ContainerName, nodeconfig.FileName)}
	if normal.Type == types.NetworkNodeType_ChainMakerNode {
		root := fmt.Sprintf("/chainmaker-go/config/wx-org%d.chainmaker.org", normal.Id)
		paths = []string{root + "/chainmaker.yml", root + "/chainconfig/bc1.yml", root + "/log.yml"}
	}
	return nodeinspect.Read(ctx, t.client, normal.ContainerId, paths)
}
