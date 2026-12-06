package topology

import (
	"fmt"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

// GetState 进行拓扑状态的获取
func GetState(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	directory, err := os.Getwd()
	logger.GetLogger("TOPOLOGY").Debug(directory)
	// 进行所有的 topology 的获取
	AllTopologyNames, err := listTopologyNames()
	logger.GetLogger("TOPOLOGY").Debug(AllTopologyNames)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status": fmt.Sprintf("get all topology names err: %v", err),
		})
		return
	}

	// 如果当前拓扑为空的话, 就直接返回
	if topologyentity.Instance == nil {
		c.JSON(http.StatusOK, gin.H{
			"state":              "down",
			"all_topology_names": AllTopologyNames,
		})
		return
	}

	// 上次销毁失败，提示前端需要清理后才能重新启动
	if lifecycle.TopologyFailure() != "" {
		c.JSON(http.StatusOK, gin.H{
			"state":              "failed",
			"cleanup_required":   true,
			"message":            lifecycle.TopologyFailure(),
			"all_topology_names": AllTopologyNames,
		})
		return
	}

	containerNameToPortMapping := make(map[string]int)

	for _, abstractNode := range topologyentity.Instance.AllAbstractNodes {
		var normalNode *normal_node.NormalNode
		normalNode, _ = abstractNode.GetNormalNodeFromAbstractNode()
		containerNameToPortMapping[normalNode.ContainerName] = configs.TopConfiguration.StartTopologyParams.ServicesConfig.WebConfig.StartPort + int(abstractNode.Node.ID()) + 1
	}

	c.JSON(http.StatusOK, gin.H{
		"state":                          "up",
		"topology_params":                topologyentity.Instance.TopologyStartParams, // 如果已经创建完成了, 还需要进行创建的参数的返回
		"links":                          topologyentity.Instance.AllLinksMap,         // 直接返回一个 map
		"all_topology_names":             AllTopologyNames,
		"container_name_to_port_mapping": containerNameToPortMapping,
	})
}
