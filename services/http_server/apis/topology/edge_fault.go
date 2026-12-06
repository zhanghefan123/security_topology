package topology

import (
	"net/http"

	"github.com/gin-gonic/gin"

	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

func topologyEdgeFault(c *gin.Context, update, generalLoss bool) {
	var request topologyentity.EdgeFaultRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "链路故障参数格式错误"})
		return
	}
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	if topologyentity.Instance == nil || lifecycle.TopologyFailure() != "" {
		c.JSON(http.StatusConflict, gin.H{"message": "请先启动拓扑并完成清理"})
		return
	}
	var snapshot any
	var err error
	if generalLoss {
		snapshot, err = topologyentity.Instance.LinkLoss(c.Request.Context(), request, update)
	} else {
		snapshot, err = topologyentity.Instance.EdgeFault(c.Request.Context(), request, update)
	}
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}
	// 双向操作分别返回结果：一个方向失败时，保留另一个方向的成功信息。
	c.JSON(http.StatusOK, snapshot)
}

func GetEdgeFault(c *gin.Context) { topologyEdgeFault(c, false, false) }

func SetEdgeFault(c *gin.Context) { topologyEdgeFault(c, true, false) }

// GetLinkLoss / SetLinkLoss 控制通用链路丢包，不经过节点的 MAB 控制服务。
func GetLinkLoss(c *gin.Context) { topologyEdgeFault(c, false, true) }
func SetLinkLoss(c *gin.Context) { topologyEdgeFault(c, true, true) }
