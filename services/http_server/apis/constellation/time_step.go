package constellation

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/configs"
	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

func SetTimeStep(c *gin.Context) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	instance := constellationentity.ConstellationInstance
	if instance == nil || lifecycle.ConstellationFailure() != "" {
		c.JSON(http.StatusConflict, gin.H{"message": "星座尚未运行或需要清理"})
		return
	}
	request := &constellationentity.TimeStampParameter{}
	if err := c.ShouldBindJSON(request); err != nil || request.TimeStep <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "时间步长必须是正整数"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	key := configs.TopConfiguration.StartTopologyParams.ConstellationConfig.TimeStepKey
	if _, err := instance.EtcdClient.Put(ctx, key, strconv.Itoa(request.TimeStep)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": fmt.Sprintf("更新时间步长失败: %v", err)})
		return
	}
	instance.TimeStep = request.TimeStep
	c.JSON(http.StatusOK, gin.H{"message": "change time step successfully"})
}
