package topology

import (
	"context"
	"errors"
	"fmt"
	"time"

	"zhanghefan123/security_topology/api/chain_api/benchmark"
	"zhanghefan123/security_topology/api/etcd_api"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/docker/client"
	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	"zhanghefan123/security_topology/modules/entities/real_entities/performance_monitor"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
	"zhanghefan123/security_topology/services/http_server/params/startup"
	"zhanghefan123/security_topology/utils/pvm"
)

var topologyKernel pvm.Lease // Protected by the shared lifecycle lock.

// prepareTopologyConfig 在调用者持有 lifecycle 写锁时处理并发布启动配置。
func prepareTopologyConfig(topologyStartParams *startup.StartTopologyParams) error {
	if err := startup.ProcessStartTopologyParams(topologyStartParams); err != nil {
		return err
	}
	configs.TopConfiguration.StartTopologyParams = topologyStartParams
	return nil
}

// startTopology 在调用者持有 lifecycle 写锁时启动拓扑，失败时保留现场。
func startTopology(topologyParams *startup.StartTopologyParams) (err error) {
	report := func(percent int, step string) {
		lifecycle.UpdateProgress("topology", step, percent)
	}
	lifecycle.ResetProgress("topology")
	defer func() {
		if err != nil {
			lifecycle.FinishProgress("topology", "failed", err.Error())
		} else {
			lifecycle.FinishProgress("topology", "done", "")
		}
	}()
	if constellationentity.ConstellationInstance != nil {
		return fmt.Errorf("请先销毁或清理当前星座，再启动拓扑")
	}
	if topologyentity.Instance != nil {
		return fmt.Errorf("请先销毁或清理当前拓扑，再重新启动")
	}
	report(0, "处理参数")
	// 1. 根据 params 设置 local config
	if err = prepareTopologyConfig(topologyParams); err != nil {
		return fmt.Errorf("process topology parameters: %w", err)
	}
	report(5, "连接 Docker")
	// 2. 初始化 dockerClient
	dockerClient, err := client.NewDockerClient()
	if err != nil {
		return fmt.Errorf("create docker client err: %w", err)
	}
	// 检查 Docker 是否可用，避免后续创建容器时才失败
	pingContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	_, pingErr := dockerClient.Ping(pingContext)
	cancel()
	if pingErr != nil {
		dockerClient.Close()
		return fmt.Errorf("连接 Docker 失败: %w", pingErr)
	}
	report(10, "连接 Etcd")
	// 3. 初始化 etcdClient
	listenAddr := configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress
	listenPort := configs.TopConfiguration.StartTopologyParams.ServicesConfig.EtcdConfig.ClientPort
	etcdClient, err := etcd_api.NewEtcdClient(listenAddr, listenPort)
	if err != nil {
		dockerClient.Close()
		return fmt.Errorf("create etcd client err: %w", err)
	}

	report(15, "创建拓扑实例")
	// 4. 创建拓扑实例
	topologyentity.Instance = topologyentity.NewTopology(dockerClient, etcdClient, topologyParams)
	performance_monitor.Instance = performance_monitor.NewMonitorManager(etcdClient)

	// 启动失败保留容器（包括已退出的容器）、链路和客户端，供排查或显式停止。
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("topology startup interrupted: %v", recovered)
		}
		if err == nil {
			return
		}
		topologyentity.Instance.Progress = nil
		err = fmt.Errorf("%w; failure scene retained: inspect containers before explicit topology cleanup", err)
		lifecycle.SetTopologyFailure(err.Error())
		logger.GetLogger("TOPOLOGY").WithError(err).Error("topology startup failed; containers and links retained for inspection; explicit cleanup required")
	}()

	// 5. 进行 init (初始化阶段: 15% - 55%)
	topologyentity.Instance.Progress = func(step string, index, total int) {
		pct := 15
		if total > 0 {
			pct = 15 + index*40/total
		}
		lifecycle.UpdateProgress("topology", step, pct)
	}
	if err = topologyentity.Instance.Init(); err != nil {
		return fmt.Errorf("init topology err: %w", err)
	}
	if err = lifecycle.AcquireNodeKernel(&topologyKernel, "topology", 55, topologyentity.Instance.AllAbstractNodes); err != nil {
		return err
	}
	report(55, "初始化性能监控")
	if err = performance_monitor.Instance.Init(); err != nil {
		return fmt.Errorf("init performance monitor err: %w", err)
	}
	// 6. 进行start (启动阶段: 60% - 95%)
	topologyentity.Instance.Progress = func(step string, index, total int) {
		pct := 60
		if total > 0 {
			pct = 60 + index*35/total
		}
		lifecycle.UpdateProgress("topology", step, pct)
	}
	if err = topologyentity.Instance.Start(); err != nil {
		return fmt.Errorf("start topology err: %w", err)
	}
	report(95, "启动性能监控")
	if err = performance_monitor.Instance.Start(); err != nil {
		return fmt.Errorf("start performance monitor err: %w", err)
	}
	topologyentity.Instance.Progress = nil
	lifecycle.SetTopologyFailure("")
	return nil
}

// stopTopology 在调用者持有 lifecycle 写锁时清理拓扑，失败时保留实例以便重试。
func stopTopology() (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("stop topology panicked: %v", recovered)
		}
	}()

	// Stop SDK traffic before deleting its endpoints or replacing runtime config.
	if err := benchmark.StopAndWait(); err != nil {
		return err
	}

	// 同时捕获监控与拓扑两部分的移除错误，而不是只取其一
	var monitorErr error
	if performance_monitor.Instance != nil {
		monitorErr = performance_monitor.Instance.Remove()
	}
	if topologyentity.Instance != nil {
		topologyentity.Instance.Progress = func(step string, index, total int) {
			lifecycle.UpdateProgress("topology", step, lifecycle.PercentOf(index, total))
		}
		defer func() {
			if topologyentity.Instance != nil {
				topologyentity.Instance.Progress = nil
			}
		}()
	}
	var topoErr error
	if topologyentity.Instance != nil {
		topoErr = topologyentity.Instance.Remove()
	}
	if err = errors.Join(monitorErr, topoErr); err != nil {
		// 销毁失败时保留 Instance，便于前端重试销毁；不要复位状态
		return fmt.Errorf("remove topology err: %w", err)
	}
	if err = lifecycle.ReleaseNodeKernel(&topologyKernel, "topology"); err != nil {
		return err // Retain Instance and ownership so stop can retry.
	}

	if topologyentity.Instance != nil {
		topologyentity.Instance.CloseClients()
	}
	topologyentity.Instance = nil
	performance_monitor.ResetPerformanceMonitorMapping()
	if configs.TopConfiguration.DefaultStartTopologyParams != nil {
		configs.TopConfiguration.StartTopologyParams = configs.TopConfiguration.DefaultStartTopologyParams
	}
	return nil
}
