package http_server

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/logger"
	blockchainapi "zhanghefan123/security_topology/services/http_server/apis/blockchain"
	constellationapi "zhanghefan123/security_topology/services/http_server/apis/constellation"
	lifecycleapi "zhanghefan123/security_topology/services/http_server/apis/lifecycle"
	nodeapi "zhanghefan123/security_topology/services/http_server/apis/node"
	topologyapi "zhanghefan123/security_topology/services/http_server/apis/topology"
)

var postRoutes = map[string]gin.HandlerFunc{
	// 固定拓扑：存储、生命周期、传输和链路配置。
	"/getTopologyState":               topologyapi.GetState,
	"/prepareExperiment":              topologyapi.PrepareExperiment,
	"/startTopology":                  topologyapi.Start,
	"/startTopologySimple":            topologyapi.StartFromWeb,
	"/startTopologyExperiment":        topologyapi.StartFromExperiment,
	"/stopTopology":                   topologyapi.Stop,
	"/saveTopology":                   topologyapi.Save,
	"/getTopologyDescription":         topologyapi.GetDescription,
	"/getTopologyTraffic":             topologyapi.GetTraffic,
	"/startTopologyTraffic":           topologyapi.StartTraffic,
	"/stopTopologyTraffic":            topologyapi.StopTraffic,
	"/getTopologyEdgeFault":           topologyapi.GetEdgeFault,
	"/getTopologyLinkLoss":            topologyapi.GetLinkLoss,
	"/setTopologyLinkLoss":            topologyapi.SetLinkLoss,
	"/setTopologyEdgeFault":           topologyapi.SetEdgeFault,
	"/regenerateMultipathInformation": topologyapi.RegenerateMultipath,

	// 星座：生命周期、位置、时间步长和传输。
	"/getConstellationState":     constellationapi.GetState,
	"/getInstancePositions":      constellationapi.GetPositions,
	"/startConstellation":        constellationapi.Start,
	"/stopConstellation":         constellationapi.Stop,
	"/changeTimeStep":            constellationapi.SetTimeStep,
	"/getConstellationTraffic":   constellationapi.GetTraffic,
	"/startConstellationTraffic": constellationapi.StartTraffic,
	"/stopConstellationTraffic":  constellationapi.StopTraffic,

	// 区块链：统一压测和 Fabric 初始化。
	"/startTxRateTest":            blockchainapi.StartBenchmark,
	"/stopTxRateTest":             blockchainapi.StopBenchmark,
	"/getTxRateTest":              blockchainapi.GetBenchmark,
	"/installChannelAndChaincode": blockchainapi.InstallFabricChannelAndChaincode,

	// 节点：信息、终端、历史监控和传输服务发现。
	"/startWebShell":             nodeapi.StartWebShell,
	"/stopWebShell":              nodeapi.StopWebShell,
	"/getNodeDetails":            nodeapi.GetDetails,
	"/getNodeMABStatus":          nodeapi.GetMABStatus,
	"/getTrafficNodes":           nodeapi.GetTrafficServices,
	"/startCaptureInterfaceRate": nodeapi.GetPerformanceHistory,  // 节点监控
	"/stopCaptureInterfaceRate":  nodeapi.StopPerformanceCapture, // 节点监控

	// 共用启动、销毁进度，保留旧 URL。
	"/getStopProgress": lifecycleapi.GetProgress,
}

// CORSMiddleware 中间件处理跨域问题
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// AuthMiddleware 提供可选的共享令牌鉴权。仅当通过环境变量
// SECURITY_TOPOLOGY_AUTH_TOKEN 配置了令牌时才生效；未配置时保持原有开放行为，
// 便于本地开发与现有前端/CLI 兼容。生产环境应设置该令牌以保护管理接口。
func AuthMiddleware() gin.HandlerFunc {
	token := os.Getenv("SECURITY_TOPOLOGY_AUTH_TOKEN")
	return func(c *gin.Context) {
		if token == "" {
			c.Next()
			return
		}
		if c.GetHeader("Authorization") != "Bearer "+token {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"message": "unauthorized",
			})
			return
		}
		c.Next()
	}
}

// InitRouter 进行 gin 引擎的创建
func InitRouter() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(accessLogger())
	r.Use(gin.RecoveryWithWriter(recoveryWriter{}))
	r.Use(CORSMiddleware())
	r.Use(AuthMiddleware())
	for route, callback := range postRoutes {
		r.POST(route, callback)
	}
	return r
}

// Successful polling belongs in debug logs; failures and slow requests are never skipped.
var pollingRoutes = map[string]bool{
	"/getInstancePositions": true, "/getStopProgress": true,
	"/getTopologyTraffic": true, "/getConstellationTraffic": true,
	"/getTxRateTest": true, "/getTopologyState": true,
	"/getConstellationState": true, "/getNodeDetails": true,
	"/getTopologyEdgeFault": true, "/getTrafficNodes": true,
	"/getTopologyLinkLoss": true,
}

func accessLogger() gin.HandlerFunc {
	log := logger.GetLogger("HTTP")
	threshold := logger.SlowRequestDuration(configs.TopConfiguration.Logging)
	if threshold <= 0 {
		threshold = 2 * time.Second
	}
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		elapsed := time.Since(start)
		entry := log.WithFields(logrus.Fields{
			"method": c.Request.Method, "path": c.Request.URL.Path,
			"status": c.Writer.Status(), "elapsed_ms": elapsed.Milliseconds(),
		})
		switch {
		case c.Writer.Status() >= 500:
			entry.Error("request failed")
		case c.Writer.Status() >= 400:
			entry.Warn("request rejected")
		case elapsed >= threshold:
			entry.Warn("slow request completed")
		case c.Request.Method == http.MethodOptions || pollingRoutes[c.Request.URL.Path]:
			entry.Debug("request completed")
		default:
			entry.Info("request completed")
		}
	}
}

type recoveryWriter struct{}

func (recoveryWriter) Write(p []byte) (int, error) {
	logger.GetLogger("HTTP").Error(fmt.Sprintf("panic recovered: %s", p))
	return len(p), nil
}
