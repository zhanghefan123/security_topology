package constellation

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

func Start(c *gin.Context) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if topologyentity.Instance != nil {
		c.JSON(http.StatusConflict, gin.H{"message": "请先销毁当前拓扑，再启动星座"})
		return
	}
	if constellationentity.ConstellationInstance != nil {
		c.JSON(http.StatusConflict, gin.H{"message": "星座已存在，请先销毁或清理后再启动", "cleanup_required": lifecycle.ConstellationFailure() != ""})
		return
	}
	request := &constellationentity.Parameters{OrbitConfig: constellationentity.DefaultOrbitConfig()}
	if err := c.ShouldBindJSON(request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": fmt.Sprintf("星座参数格式错误: %v", err)})
		return
	}
	if err := request.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	lifecycle.ResetProgress("constellation")
	if err := startConstellation(request); err != nil {
		lifecycle.FinishProgress("constellation", "failed", err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"status": "failed", "message": err.Error(), "cleanup_required": constellationentity.ConstellationInstance != nil})
		return
	}
	lifecycle.FinishProgress("constellation", "done", "")
	c.JSON(http.StatusOK, gin.H{"status": "up", "message": "successfully start the constellation"})
}

func Stop(c *gin.Context) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if constellationentity.ConstellationInstance == nil {
		c.JSON(http.StatusOK, gin.H{"status": "down", "message": "constellation already stopped"})
		return
	}
	lifecycle.ResetProgress("constellation")
	if err := stopConstellation(); err != nil {
		lifecycle.SetConstellationFailure(err.Error())
		lifecycle.FinishProgress("constellation", "failed", err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"status": "failed", "cleanup_required": true, "message": err.Error()})
		return
	}
	lifecycle.FinishProgress("constellation", "done", "")
	c.JSON(http.StatusOK, gin.H{"status": "down", "message": "successfully stop the constellation"})
}
