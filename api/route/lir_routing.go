package route

import (
	"fmt"
	"gonum.org/v1/gonum/graph/path"
	"gonum.org/v1/gonum/graph/simple"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// GenerateLiRRoutes 为 path_validation 到所有目的节点生成结构化路由。
func GenerateLiRRoutes(abstractNode *node.AbstractNode, linksMap *map[string]map[string]*link.AbstractLink, graphTmp *simple.DirectedGraph) ([]nodeconfig.Route, error) {
	var err error
	var linkIdentifier int
	var sourceNode int64
	var destinationNode int64
	finalResult := []nodeconfig.Route{}
	shortestPath := path.DijkstraFrom(abstractNode, graphTmp)
	iterator := graphTmp.Nodes()
	for {
		linkIdentifiers := make([]int, 0)
		nodeIds := make([]int, 0)
		hasNext := iterator.Next()
		if !hasNext {
			break
		}
		currentDestination := iterator.Node()
		if currentDestination.ID() != abstractNode.Node.ID() {
			// 不用计算到地面站的路径 (过程和 GenerateSegmentRoutingStrings 基本一致)
			var currentDestinationNormal *normal_node.NormalNode
			currentDestinationNormal, err = GetNormalNodeFromGraphNode(currentDestination)
			if err != nil {
				return nil, fmt.Errorf("cannot convert graph node to normal node: %w", err)
			}
			if currentDestinationNormal.Type == types.NetworkNodeType_GroundStation {
				continue
			}

			hopList, _ := shortestPath.To(currentDestination.ID())
			if len(hopList) < 2 {
				continue
			}
			sourceNode = hopList[0].ID() + 1                   // 这里使用 + 1 的原因是 graph Node 的 ID 从 0 开始
			destinationNode = hopList[len(hopList)-1].ID() + 1 // 这里使用 + 1 的原因是 graph Node 的 ID 从 0 开始

			// 每一跳对应一条实际链路，不再跳过或拼接 NormalRouter。
			for index := 0; index < len(hopList)-1; index++ {
				_, linkIdentifier, err = GetAbstractLink(hopList, index, index+1, linksMap)
				if err != nil {
					return nil, err
				}
				linkIdentifiers = append(linkIdentifiers, linkIdentifier)
				nodeIds = append(nodeIds, int(hopList[index+1].ID()+1))
			}
		} else {
			continue
		}
		finalResult = append(finalResult, nodeconfig.Route{Source: int(sourceNode), Destination: int(destinationNode), LinkIDs: linkIdentifiers, NodeIDs: nodeIds})
	}
	return finalResult, nil
}
