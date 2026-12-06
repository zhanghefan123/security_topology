package topology

import (
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/configs"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	fsutil "zhanghefan123/security_topology/utils/fs"
)

// ensureTopologyDirectory 兼容部署工具不上传空目录的情况。
func ensureTopologyDirectory() error {
	directory := configs.TopConfiguration.PathConfig.TopologiesDir
	if err := os.MkdirAll(directory, 0755); err != nil {
		return fmt.Errorf("create topology directory %q: %w", directory, err)
	}
	return nil
}

// listTopologyNames 获取所有拓扑的名称
func listTopologyNames() ([]string, error) {
	if err := ensureTopologyDirectory(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(configs.TopConfiguration.PathConfig.TopologiesDir)
	if err != nil {
		return nil, fmt.Errorf("read topology directory: %w", err)
	}

	// 加载接口只读取当前目录的 .txt 文件，列表使用相同的范围。
	allTopologyNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".txt" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".txt")
		if _, err := topologyFilePath(name); err != nil {
			continue
		}
		allTopologyNames = append(allTopologyNames, name)
	}

	return allTopologyNames, nil
}

// topologyFilePath 校验拓扑名称并返回其在拓扑目录内的绝对路径，防止路径穿越
func topologyFilePath(topologyName string) (string, error) {
	if topologyName == "" {
		return "", fmt.Errorf("topology name must not be empty")
	}
	if topologyName == "." || topologyName == ".." || strings.Contains(topologyName, "..") ||
		strings.ContainsAny(topologyName, `/\`) {
		return "", fmt.Errorf("invalid topology name: %s", topologyName)
	}

	topologiesDir := configs.TopConfiguration.PathConfig.TopologiesDir
	filePath := filepath.Join(topologiesDir, fmt.Sprintf("%s.txt", topologyName))
	rel, err := filepath.Rel(topologiesDir, filePath)
	if err != nil {
		return "", fmt.Errorf("resolve topology path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("topology name escapes topologies directory")
	}
	return filePath, nil
}

// GetDescription 获取拓扑描述
func GetDescription(c *gin.Context) {
	topologyParams := &topologyentity.Parameters{}
	err := c.ShouldBindJSON(topologyParams)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status": fmt.Sprintf("bind parameters error %v", err),
		})
		return
	}

	filePath, err := topologyFilePath(topologyParams.TopologyName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status": err.Error(),
		})
		return
	}

	// 进行文件的读取
	content, err := ioutil.ReadFile(filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status": fmt.Sprintf("read file error %v", err),
		})
		return
	}

	// 进行内容的返回
	c.JSON(http.StatusOK, gin.H{
		"topology_description": string(content),
	})
}

// Save 进行拓扑的存储
func Save(c *gin.Context) {
	topologyParams := &topologyentity.Parameters{}
	err := c.ShouldBindJSON(topologyParams)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status": fmt.Sprintf("bind parameters error %v", err),
		})
		return
	}

	completeFilePath, err := topologyFilePath(topologyParams.TopologyName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status": err.Error(),
		})
		return
	}

	if err := ensureTopologyDirectory(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": err.Error()})
		return
	}

	// 进行文件的写入, 写入的结果加上 txt
	err = fsutil.WriteStringIntoFile(completeFilePath, topologyParams.TopologyDescription)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status": fmt.Sprintf("write into file error %v", err),
		})
		return
	}

	// 获取所有的 names
	allTopologyNames, err := listTopologyNames()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status": fmt.Sprintf("get all topology names err: %v", err),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":             "up",
		"all_topology_names": allTopologyNames,
	})
}
