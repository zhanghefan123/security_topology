package topology

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

func RegenerateMultipath(c *gin.Context) {
	// 没有拓扑实例时无法重新生成多路径信息
	if topologyentity.Instance == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "topology instance not created",
		})
		return
	}

	// 进行信息的绑定
	regenerateMultipathInformation := &topologyparams.RegenerateMultipathInformation{}
	if err := c.BindJSON(regenerateMultipathInformation); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": fmt.Sprintf("could not bind regenerate multipath params: %v", err),
		})
		return
	}

	// 进行信息的重新生成
	if err := topologyentity.Instance.RemoveAndRegenerateMultipath(regenerateMultipathInformation.MultipathType, regenerateMultipathInformation.MultipathFileName); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": fmt.Sprintf("regenerate multipath information failed: %v", err),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "regenerate multipath information succeed",
	})
}
