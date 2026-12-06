package node

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/configs"
	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/modules/webshell"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
	"zhanghefan123/security_topology/utils/network"
)

type StopWebShellRequest struct {
	Pid int `json:"pid"`
}

func StartWebShell(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	// 如果已经不存在实例了则返回错误
	if topologyentity.Instance == nil && constellationentity.ConstellationInstance == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "instance not created",
		})
		return
	}

	// 进行参数绑定
	startWebShellRequest := &NodeRequest{}
	err := c.BindJSON(startWebShellRequest)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "could not bind start web shell params",
		})
		return
	}

	// 只允许对当前拓扑或星座创建的节点容器开启 webshell。
	containerName := strings.TrimSpace(startWebShellRequest.ContainerName)
	if containerName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "container name must not be empty",
		})
		return
	}
	containerID, exists := managedNodeContainerID(containerName)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "container is not managed by the active topology or constellation",
		})
		return
	}
	if containerID == "" {
		c.JSON(http.StatusConflict, gin.H{"message": "节点容器尚未创建或已移除"})
		return
	}

	// web 控制台信息
	var webShellInfo *webshell.WebShellInfo

	// 获取 ip 地址
	hostAddr := configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress

	// 获取可用端口
	availablePort, err := network.GetAvailablePort()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": fmt.Sprintf("get available port failed: %s", err.Error()),
		})
		return
	}

	// 获取初始化 command
	initCommand := "docker"
	initCommandArgs := []string{"exec", "-it", containerID, "/bin/bash"}

	// 创建 webshell
	webShellInfo, err = webshell.StartWebShell(c.Request.Context(), hostAddr, availablePort, true, initCommand, initCommandArgs, 5)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": fmt.Sprintf("start web shell failed: %s", err.Error()),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"address": webShellInfo.Address,
		"port":    webShellInfo.Port,
		"pid":     webShellInfo.Pid,
	})
}

func StopWebShell(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	// 进行参数绑定
	stopWebShellRequest := &StopWebShellRequest{}
	err := c.BindJSON(stopWebShellRequest)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "could not bind stop web shell params",
		})
		return
	}

	// 调用方法进行 webshell 的关闭
	err = webshell.StopWebShell(stopWebShellRequest.Pid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": fmt.Sprintf("stop web shell failed: %s", err.Error()),
		})
		return
	}

	// 打印关闭消息
	logger.GetLogger("WEBSHELL").Debugf("stop web shell pid=%d", stopWebShellRequest.Pid)

	c.JSON(http.StatusOK, gin.H{
		"message": "stop web shell success",
	})
}
