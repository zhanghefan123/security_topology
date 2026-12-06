package topology

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"zhanghefan123/security_topology/cmd/variables"
	"zhanghefan123/security_topology/configs"
	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

// PrepareExperiment 在无拓扑或所有在线节点已重置时切换实验编号。
// 链业务监控仍绑定拓扑生命周期，不允许借此接口切换正在运行的区块链任务。
func PrepareExperiment(c *gin.Context) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if constellationentity.ConstellationInstance != nil {
		c.JSON(http.StatusConflict, gin.H{"message": "destroy the current topology before preparing another experiment"})
		return
	}
	var request struct {
		Number        *int   `json:"experiment_number"`
		PreviousRunID string `json:"previous_run_id"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.Number == nil || *request.Number < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "experiment_number must be a nonnegative integer"})
		return
	}
	if instance := topologyentity.Instance; instance != nil {
		if request.PreviousRunID == "" || instance.ChainMakerEnabled || instance.FabricEnabled || instance.FiscoBcosEnabled || lifecycle.TopologyFailure() != "" {
			c.JSON(http.StatusConflict, gin.H{"message": "only a reset online topology can be reused"})
			return
		}
		if err := verifyResetNodes(c, request.PreviousRunID); err != nil {
			c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
			return
		}
	}
	variables.UserSelectedExperimentNumber = *request.Number
	c.JSON(http.StatusOK, gin.H{"status": "ready", "experiment_number": *request.Number})
}

func verifyResetNodes(c *gin.Context, previous string) error {
	client := &http.Client{Timeout: 3 * time.Second}
	for _, node := range topologyentity.Instance.AllAbstractNodes {
		n, err := node.GetNormalNodeFromAbstractNode()
		if err != nil {
			return fmt.Errorf("node %d reset status: %w", node.Node.ID()+1, err)
		}
		// 与容器端口映射共用节点控制配置；网页终端端口不提供 MAB 接口。
		port, err := nodeconfig.TrafficControlPort(n.Config)
		if err != nil {
			return fmt.Errorf("node %d reset status: %w", node.Node.ID()+1, err)
		}
		if port == 0 {
			return fmt.Errorf("node %d reset status: traffic control service is not configured", node.Node.ID()+1)
		}
		address := net.JoinHostPort(configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress, strconv.Itoa(port))
		request, err := http.NewRequestWithContext(c.Request.Context(), "POST", "http://"+address+"/mabRunStatus", strings.NewReader("{}"))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return fmt.Errorf("node %d reset status: %w", node.Node.ID()+1, err)
		}
		var state struct {
			Status string `json:"status"`
			Result struct {
				RunID string `json:"run_id"`
				State string `json:"state"`
			} `json:"result"`
		}
		err = json.NewDecoder(response.Body).Decode(&state)
		response.Body.Close()
		if err != nil || response.StatusCode != http.StatusOK || state.Status != "success" || state.Result.RunID != previous || state.Result.State != "reset" {
			return fmt.Errorf("node %d has not reset run %s", node.Node.ID()+1, previous)
		}
	}
	return nil
}
