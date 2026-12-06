package nodes

import (
	"fmt"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/entities/types"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

type Router struct {
	*normal_node.NormalNode
	Options topologyparams.NodeParam
}

// NewRouter 创建新的路由器
func NewRouter(nodeId int, X, Y float64) *Router {
	routerType := types.NetworkNodeType_Router
	normalNode := normal_node.NewNormalNode(
		types.NetworkNodeType_Router,
		nodeId,
		fmt.Sprintf("%s-%d", routerType.String(), nodeId),
	)
	normalNode.X = X
	normalNode.Y = Y
	return &Router{
		NormalNode: normalNode,
		Options:    topologyparams.NodeParam{Type: "Router", Index: nodeId},
	}
}

// NewRouterWithOptions also accepts old LirNode inputs. Preserve their wire
// identity, interface prefix and ports for existing experiment clients.
func NewRouterWithOptions(options topologyparams.NodeParam) *Router {
	router := NewRouter(options.Index, options.X, options.Y)
	router.Options = options
	if options.Type == "LirNode" {
		router.Type = types.NetworkNodeType_LirNode
		router.ContainerName = fmt.Sprintf("LirNode-%d", options.Index)
	}
	return router
}
