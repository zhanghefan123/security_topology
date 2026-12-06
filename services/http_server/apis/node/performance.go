package node

import (
	"encoding/json"
	"io/ioutil"
	"net/http"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/modules/entities/real_entities/performance_monitor"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

// GetPerformanceHistory 返回已有节点监控的历史数据，不创建新的采集任务。
func GetPerformanceHistory(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	if topologyentity.Instance == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "already shutdown",
		})
		return
	}
	// 1. 进行参数绑定 -> 从而进行容器名的获取
	var performanceMonitor *performance_monitor.PerformanceMonitor
	var ok bool
	captureRateRequest := NodeRequest{}
	err := c.ShouldBindJSON(&captureRateRequest)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "could not capture instance performance",
		})
		return
	}

	if rejectChainMakerHistory(c, captureRateRequest.ContainerName) {
		return
	}

	// 2. 判断是否已经存在了相应的监听实例, 如果已经存在就进行数据的返回
	if performanceMonitor, ok = performance_monitor.LookupPerformanceMonitor(captureRateRequest.ContainerName); ok {
		if types.IsBlockChainType(performanceMonitor.NormalNode.Type) {
			c.JSON(http.StatusOK, gin.H{
				"time_list":                 performanceMonitor.TimeList,
				"interface_rate_list":       performanceMonitor.InterfaceRateList,
				"cpu_ratio_list":            performanceMonitor.CpuRatioList,
				"memory_list":               performanceMonitor.MemoryMBList,
				"block_ratio_list":          performanceMonitor.BlockHeightPercentageList,
				"connected_count_list":      performanceMonitor.ConnectedCountList,
				"half_connected_count_list": performanceMonitor.HalfConnectedCountList,
				"time_out_list":             performanceMonitor.RequestTimeoutList,
				"message_count_list":        performanceMonitor.MessageCountList,
			})
		} else {
			// 普通节点只返回接口速率、CPU 和内存历史。
			c.JSON(http.StatusOK, gin.H{
				"time_list":           performanceMonitor.TimeList,
				"interface_rate_list": performanceMonitor.InterfaceRateList,
				"cpu_ratio_list":      performanceMonitor.CpuRatioList,
				"memory_list":         performanceMonitor.MemoryMBList,
			})
		}
		return
	}
}

// StopPerformanceCapture 保存已有历史结果并移除节点监控。
func StopPerformanceCapture(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	// 1. 如果已经不存在了就返回错误
	if topologyentity.Instance == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"state": "down",
		})
		return
	}
	body, err := ioutil.ReadAll(c.Request.Body)
	// 2. 进行参数绑定
	captureRateRequest := NodeRequest{}
	err = json.Unmarshal(body, &captureRateRequest)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "could not bind capture rate params",
		})
		return
	}

	// 2. 进行写入
	if rejectChainMakerHistory(c, captureRateRequest.ContainerName) {
		return
	}
	abstractNode := topologyentity.Instance.AbstractNodesMap[captureRateRequest.ContainerName]
	performanceMonitor, err := performance_monitor.GetPerformanceMonitor(abstractNode)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "get performance monitor failed",
		})
		return
	}
	if performanceMonitor == nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "performance monitor not found",
		})
		return
	}
	err = performance_monitor.WriteResultIntoFile(performanceMonitor)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "write result into file error",
		})
		return
	}

	// 3. 拿到对应的抽象节点并调用 Remove 逻辑
	err = performance_monitor.RemovePerformanceMonitor(abstractNode)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "could not remove performance_monitor monitor",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "successfully stop captured instance performance",
	})
}

func rejectChainMakerHistory(c *gin.Context, name string) bool {
	abstract, ok := topologyentity.Instance.AbstractNodesMap[name]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"message": "node is not managed by this topology"})
		return true
	}
	if abstract.Type == types.NetworkNodeType_ChainMakerNode {
		c.JSON(http.StatusGone, gin.H{"message": "ChainMaker 节点历史指标已停用，请使用节点信息快照"})
		return true
	}
	return false
}
