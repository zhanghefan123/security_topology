package node

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

func GetMABStatus(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	var request struct {
		NodeRequest
		Target string `json:"target"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.ContainerName) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请提供节点名称"})
		return
	}
	instance := topologyentity.Instance
	if instance == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "固定拓扑尚未启动或已停止"})
		return
	}
	name := strings.TrimSpace(request.ContainerName)
	if _, ok := instance.AbstractNodesMap[name]; !ok {
		c.JSON(http.StatusNotFound, gin.H{"message": "节点不属于当前拓扑"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	view, err := instance.NodeMABStatus(ctx, name, strings.TrimSpace(request.Target))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, view)
}
