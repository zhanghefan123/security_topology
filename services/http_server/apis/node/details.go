package node

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/nodeinspect"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

func GetDetails(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	var request NodeRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.ContainerName) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请提供节点名称"})
		return
	}
	if topologyentity.Instance == nil && constellationentity.ConstellationInstance == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "拓扑或星座尚未启动或已停止"})
		return
	}
	name := strings.TrimSpace(request.ContainerName)
	if _, ok := managedNodeContainerID(name); !ok {
		c.JSON(http.StatusNotFound, gin.H{"message": "节点不属于当前拓扑或星座"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	var snapshot *nodeinspect.Snapshot
	var err error
	if instance := constellationentity.ConstellationInstance; instance != nil {
		snapshot, err = instance.NodeDetails(ctx, name)
	} else {
		snapshot, err = topologyentity.Instance.NodeDetails(ctx, name)
	}
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, snapshot)
}
