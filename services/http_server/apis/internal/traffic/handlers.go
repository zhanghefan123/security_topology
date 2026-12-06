package traffic

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/modules/trafficviz"
)

// Accessor 在对应模拟场景的生命周期读锁内获取传输管理器并执行操作。
// 参数解析发生在调用 Accessor 之前，与原接口的加锁顺序一致。
type Accessor func(*gin.Context, func(*trafficviz.Manager))

func Start(c *gin.Context, access Accessor) {
	var request trafficviz.Request
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "传输参数格式错误"})
		return
	}
	access(c, func(m *trafficviz.Manager) {
		snapshot, err := m.Start(request)
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"task": snapshot})
	})
}

func Stop(c *gin.Context, access Accessor) {
	var request struct {
		ID string `json:"id"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.ID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "缺少传输任务 ID"})
		return
	}
	access(c, func(m *trafficviz.Manager) {
		if err := m.Stop(request.ID); err != nil {
			c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"task": m.Snapshot()})
	})
}
