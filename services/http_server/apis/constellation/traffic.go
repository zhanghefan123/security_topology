package constellation

import (
	"net/http"

	"github.com/gin-gonic/gin"

	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	"zhanghefan123/security_topology/modules/trafficviz"
	"zhanghefan123/security_topology/services/http_server/apis/internal/traffic"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

func withTraffic(c *gin.Context, action func(*trafficviz.Manager)) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	instance := constellationentity.ConstellationInstance
	if instance == nil || lifecycle.ConstellationFailure() != "" {
		c.JSON(http.StatusConflict, gin.H{"message": "请先启动星座并完成清理"})
		return
	}
	manager, err := instance.TrafficManager()
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}
	action(manager)
}

func GetTraffic(c *gin.Context) {
	withTraffic(c, func(m *trafficviz.Manager) {
		c.JSON(http.StatusOK, gin.H{"stations": m.Stations(), "task": m.Snapshot()})
	})
}

// StartTraffic 启动传输；参数解析与错误响应由共用处理函数负责。
func StartTraffic(c *gin.Context) { traffic.Start(c, withTraffic) }

// StopTraffic 停止指定任务，保留当前任务的结果快照。
func StopTraffic(c *gin.Context) { traffic.Stop(c, withTraffic) }
