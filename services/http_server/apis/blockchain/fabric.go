package blockchain

import (
	"fmt"
	"net/http"
	"os/exec"
	"strconv"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/configs"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/utils/process"
)

func InstallFabricChannelAndChaincode(c *gin.Context) {
	// 1. 判断拓扑是否已经启动
	if topologyentity.Instance == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"message": "topology instance is nil",
		})
		return
	}

	// 2. 判断是否是 fabric
	if topologyentity.Instance.TopologyStartParams.BlockChainParams.BasicBlockChainParmas.BlockchainType != types.ChainType_HyperledgerFabric {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "blockchain type is not fabric",
		})
		return
	}

	// 3. 判断是否进行了链码的安装
	if topologyentity.Instance.ChannelAndChainCodeInstalled {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "chaincode already installed",
		})
		return
	}

	// 4. 进行链码的安装
	testNetworkPath := configs.TopConfiguration.PathConfig.FabricNetworkPath
	var err error
	for _, stage := range []struct{ script, name string }{
		{"./startInstallChannel.sh", "fabric.create_channel"},
		{"./startInstallChaincode.sh", "fabric.install_chaincode"},
	} {
		command := exec.Command("bash", "-l", stage.script,
			strconv.Itoa(len(topologyentity.Instance.FabricOrdererNodes)), strconv.Itoa(len(topologyentity.Instance.FabricPeerNodes)))
		command.Dir = testNetworkPath
		if err = process.RunTask(command, stage.name); err != nil {
			break
		}
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": fmt.Sprintf("install channel and chaincode error: %s", err.Error()),
		})
		return
	}

	// 5. 返回正在测试的结果
	c.JSON(http.StatusOK, gin.H{
		"message": "channel and chaincode installed",
	})
}
