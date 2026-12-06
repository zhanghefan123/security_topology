package lifecycle

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// GetProgress 返回星座或拓扑的启动、销毁进度，不等待生命周期写锁。
func GetProgress(c *gin.Context) {
	op := c.Query("operation")
	if op == "" {
		op = "constellation"
	}
	if op != "constellation" && op != "topology" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "unsupported operation"})
		return
	}
	c.JSON(http.StatusOK, SnapshotProgress(op))
}
