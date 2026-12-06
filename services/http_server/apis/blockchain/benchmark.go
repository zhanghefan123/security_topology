package blockchain

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/api/chain_api/benchmark"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

func benchmarkResponse(c *gin.Context, code int, task *benchmark.Snapshot) {
	times, rates := []float64{}, []float64{}
	if task != nil {
		for _, sample := range task.Samples {
			times = append(times, sample.Seconds)
			rates = append(rates, sample.SuccessTPS)
		}
	}
	c.JSON(code, gin.H{"message": "success", "task": task, "time_list": times, "rate_list": rates})
}

func GetBenchmark(c *gin.Context) {
	// Keep the last result visible after stopping the topology.
	benchmarkResponse(c, http.StatusOK, benchmark.Current())
}

func StartBenchmark(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	if topologyentity.Instance == nil || lifecycle.TopologyFailure() != "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "topology is not ready"})
		return
	}
	basic := topologyentity.Instance.TopologyStartParams.BlockChainParams.BasicBlockChainParmas
	if basic.BlockchainType == types.ChainType_NonChain {
		c.JSON(http.StatusBadRequest, gin.H{"message": "no blockchain"})
		return
	}
	request := struct {
		benchmark.Options
		FiscoNodeID int `json:"fisco_node_id"`
	}{Options: benchmark.DefaultOptions()}
	if basic.ConsensusThreadCount > 0 {
		request.Concurrency = basic.ConsensusThreadCount
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&request)
	if errors.Is(err, io.EOF) {
		// Old experiment clients explicitly stop on their timeline.
		request.DurationSeconds = 0
	} else if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	} else {
		var extra any
		if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"message": "expected a single JSON object"})
			return
		}
	}
	if request.FiscoNodeID < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "fisco_node_id must not be negative"})
		return
	}
	if err := request.Options.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	if basic.BlockchainType == types.ChainType_FiscoBcos {
		selected := 0
		for _, abstractnode := range topologyentity.Instance.FiscoBcosNodes {
			if abstractnode.Status != types.NetworkNodeStatus_Started {
				continue
			}
			if request.FiscoNodeID > 0 {
				if abstractnode.Id == request.FiscoNodeID {
					selected = abstractnode.Id
					break
				}
			} else if selected == 0 || abstractnode.Id < selected {
				selected = abstractnode.Id
			}
		}
		if selected == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"message": "没有匹配的已启动 FISCO 节点"})
			return
		}
		request.FiscoNodeID = selected
	}
	task, err := benchmark.Start(basic.BlockchainType, request.Options, request.FiscoNodeID)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}
	benchmarkResponse(c, http.StatusOK, task)
}

func StopBenchmark(c *gin.Context) {
	var request struct {
		TaskID string `json:"task_id"`
	}
	err := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096)).Decode(&request)
	if err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	task, err := benchmark.Stop(request.TaskID)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
		return
	}
	benchmarkResponse(c, http.StatusOK, task)
}
