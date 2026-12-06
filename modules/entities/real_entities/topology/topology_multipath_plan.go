package topology

import (
	"context"
	"fmt"
	"strconv"
	"zhanghefan123/security_topology/modules/multipath"
)

// 仅使用当前拓扑已经分配的 graph ID 和有方向的接口，不依赖节点名称中的数字。
func (t *Topology) planMultipath(ctx context.Context, source, target, protocol string, k int) (*multipath.Plan, error) {
	nodes := []multipath.Node{}
	for _, a := range t.AllAbstractNodes {
		n, err := a.GetNormalNodeFromAbstractNode()
		if err != nil {
			return nil, err
		}
		if n.Config == nil || n.Config.Node["multipath_on_demand"] != "true" || n.Config.Node["enable_path_validation"] != "true" {
			continue
		}
		id, err := strconv.Atoi(n.Config.Node["graph_node_id"])
		if err != nil {
			return nil, fmt.Errorf("%s: invalid graph_node_id", n.ContainerName)
		}
		nodes = append(nodes, multipath.Node{Name: n.ContainerName, ID: id, Interfaces: n.Config.Interfaces})
	}
	return multipath.Build(ctx, nodes, source, target, protocol, k)
}
