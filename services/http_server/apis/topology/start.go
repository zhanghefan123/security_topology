package topology

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/configs"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
	"zhanghefan123/security_topology/services/http_server/params/startup"
)

// Start 进行拓扑的启动
func Start(c *gin.Context) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	// 1. 如果拓扑还没有启动, 那么直接返回
	if topologyentity.Instance != nil {
		if failure := lifecycle.TopologyFailure(); failure != "" {
			c.JSON(http.StatusConflict, gin.H{"message": "previous topology failure retained; inspect before explicit cleanup: " + failure})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"message": "topology already created",
		})
		return
	}

	// 2. 进行拓扑参数的绑定
	startTopologyParams := &startup.StartTopologyParams{}
	err := c.BindJSON(startTopologyParams)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": fmt.Sprintf("bindjson err: %v", err),
		})
		logger.GetLogger("TOPOLOGY").WithError(err).Warn("invalid topology request")
		return
	}

	// 3. 核心处理逻辑
	err = startTopology(startTopologyParams)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": fmt.Sprintf("start topology err: %v", err), // 既要反馈给前端
		})
		logger.GetLogger("TOPOLOGY").WithError(err).Error("topology startup failed") // 也要在服务器端进行反应
		return
	}

	// 4. 当一切正常的时候进行结果的返回
	c.JSON(http.StatusOK, gin.H{
		"message": "successfully start the topology",
	})
}

// StartFromWeb fills Web overrides from local defaults, then uses the
// same execution path as the original full-spec /startTopology endpoint.
func StartFromWeb(c *gin.Context) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if topologyentity.Instance != nil {
		if failure := lifecycle.TopologyFailure(); failure != "" {
			c.JSON(http.StatusConflict, gin.H{"message": "previous topology failure retained; inspect before explicit cleanup: " + failure})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "topology already created"})
		return
	}
	request := &startup.WebStartTopologyParams{}
	if err := c.ShouldBindJSON(request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": fmt.Sprintf("bind topology parameters: %v", err)})
		return
	}
	if configs.TopConfiguration.DefaultStartTopologyParams == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "default topology execution configuration is not loaded"})
		return
	}
	merged, err := startup.MergeWebStartTopologyParams(configs.TopConfiguration.DefaultStartTopologyParams, request)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	if err := startTopology(merged); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": fmt.Sprintf("start topology err: %v", err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "successfully start the topology"})
}

// StartFromExperiment retains CLI experiment overrides while the backend
// owns execution defaults. The original full-spec endpoint stays available.
func StartFromExperiment(c *gin.Context) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if topologyentity.Instance != nil {
		if failure := lifecycle.TopologyFailure(); failure != "" {
			c.JSON(http.StatusConflict, gin.H{"message": "previous topology failure retained; inspect before explicit cleanup: " + failure})
			return
		}
		c.JSON(http.StatusConflict, gin.H{"message": "topology already created"})
		return
	}
	request, err := startup.DecodeExperimentStartTopologyParams(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	if configs.TopConfiguration.DefaultStartTopologyParams == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "default topology execution configuration is not loaded"})
		return
	}
	merged, err := startup.MergeExperimentStartTopologyParams(configs.TopConfiguration.DefaultStartTopologyParams, request)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	if err := startTopology(merged); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "successfully start the topology"})
}

// Stop 进行拓扑的删除
func Stop(c *gin.Context) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if topologyentity.Instance == nil {
		c.JSON(http.StatusOK, gin.H{
			"status":  "down",
			"message": "images already stopped",
		})
		return
	}

	lifecycle.ResetProgress("topology")
	err := stopTopology()
	if err != nil {
		lifecycle.SetTopologyFailure(err.Error())
		lifecycle.FinishProgress("topology", "failed", err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":           "failed",
			"cleanup_required": true,
			"message":          fmt.Sprintf("stop topology err: %v", err),
		})
		return
	}

	lifecycle.SetTopologyFailure("")
	lifecycle.FinishProgress("topology", "done", "")
	c.JSON(http.StatusOK, gin.H{
		"status":  "down",
		"message": "successfully stop the images",
	})
}
