package constellation

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"zhanghefan123/security_topology/api/etcd_api"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/docker/client"
	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
	"zhanghefan123/security_topology/services/http_server/params/startup"
	"zhanghefan123/security_topology/utils/pvm"
)

// 启停流程在 lifecycle 写锁内执行；清理成功后才恢复之前的配置。
var constellationPreviousParams *startup.StartTopologyParams
var constellationKernel pvm.Lease

// Prepare a fresh execution configuration before constructing any satellite.
// Lower-level container helpers currently share StartTopologyParams; the
// lifecycle lock and mutual exclusion with topology protect that shared state.
func startConstellation(request *constellationentity.Parameters) (err error) {
	report := func(percent int, step string) {
		lifecycle.UpdateProgress("constellation", step, percent)
	}
	report(0, "准备配置")
	defaults := configs.TopConfiguration.DefaultStartTopologyParams
	if defaults == nil {
		return fmt.Errorf("星座执行默认配置尚未加载")
	}
	encoded, err := json.Marshal(defaults)
	if err != nil {
		return fmt.Errorf("copy constellation defaults: %w", err)
	}
	execution := &startup.StartTopologyParams{}
	if err = json.Unmarshal(encoded, execution); err != nil {
		return err
	}
	if request.LiREnabled != nil {
		execution.ConstellationConfig.LiREnabled = *request.LiREnabled
	}
	if err = startup.ProcessStartTopologyParams(execution); err != nil {
		return fmt.Errorf("process constellation configuration: %w", err)
	}
	if execution.ConstellationConfig.LiREnabled {
		if request.OrbitNumber*request.SatellitePerOrbit+len(request.GroundStationsParams) > 255 {
			return fmt.Errorf("启用 LiR 时，卫星和地面站总数不能超过 255")
		}
		if execution.PathValidationParams.SecPathMabConfig.Enabled {
			return fmt.Errorf("星座 LiR 不能与 SEC_PATH_MAB 同时启用，请关闭后端 SEC_PATH_MAB 配置")
		}
	}
	// Store the effective value so state responses also work for older clients
	// that omit the optional startup switch.
	lirEnabled := execution.ConstellationConfig.LiREnabled
	request.LiREnabled = &lirEnabled
	// ISL 与 GSL 均已在 ProcessStartTopologyParams 中统一换算为 bits/second。
	satelliteType := types.NetworkNodeType(execution.ConstellationConfig.SatelliteConfig.Type)
	if !types.IsSatellite(satelliteType) {
		return fmt.Errorf("unsupported constellation satellite type: %v", satelliteType)
	}
	report(10, "连接 Docker")
	dockerClient, err := client.NewDockerClient()
	if err != nil {
		return err
	}
	pingContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	_, err = dockerClient.Ping(pingContext)
	cancel()
	if err != nil {
		dockerClient.Close()
		return fmt.Errorf("连接 Docker 失败: %w", err)
	}
	report(15, "连接 Etcd")
	etcdClient, err := etcd_api.NewEtcdClient(configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress, execution.ServicesConfig.EtcdConfig.ClientPort)
	if err != nil {
		dockerClient.Close()
		return fmt.Errorf("create constellation etcd client: %w", err)
	}
	previous := configs.TopConfiguration.StartTopologyParams
	configs.TopConfiguration.StartTopologyParams = execution
	constellationPreviousParams = previous
	lifecycle.SetConstellationFailure("")
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("constellation startup interrupted: %v", recovered)
		}
		if err == nil {
			return
		}
		if constellationentity.ConstellationInstance != nil {
			constellationentity.ConstellationInstance.PreserveStartupFailure()
			err = fmt.Errorf("%w; constellation failure scene retained: inspect containers before explicit cleanup", err)
			lifecycle.SetConstellationFailure(err.Error())
			return
		}
		etcdClient.Close()
		dockerClient.Close()
		configs.TopConfiguration.StartTopologyParams = previous
		constellationPreviousParams = nil

	}()
	report(20, "创建星座实例")
	instance := constellationentity.NewConstellation(dockerClient, etcdClient, execution.ConstellationConfig.GoStartTime, request)
	constellationentity.ConstellationInstance = instance
	// 初始化阶段: 20% - 60%
	instance.Progress = func(step string, index, total int) {
		pct := 20
		if total > 0 {
			pct = 20 + index*40/total
		}
		lifecycle.UpdateProgress("constellation", step, pct)
	}
	if err = instance.Init(); err != nil {
		return fmt.Errorf("init constellation: %w", err)
	}
	if err = lifecycle.AcquireNodeKernel(&constellationKernel, "constellation", 60, instance.SatelliteAbstractNodes, instance.GroundStationAbstractNodes); err != nil {
		return err
	}
	// 启动阶段: 60% - 100%
	instance.Progress = func(step string, index, total int) {
		pct := 60
		if total > 0 {
			pct = 60 + index*40/total
		}
		lifecycle.UpdateProgress("constellation", step, pct)
	}
	if err = instance.Start(); err != nil {
		return fmt.Errorf("start constellation: %w", err)
	}
	instance.Progress = nil
	return nil
}

func stopConstellation() error {
	instance := constellationentity.ConstellationInstance
	instance.Progress = func(step string, index, total int) {
		lifecycle.UpdateProgress("constellation", step, lifecycle.PercentOf(index, total))
	}
	defer func() { instance.Progress = nil }()
	if err := instance.Remove(); err != nil {
		return fmt.Errorf("清理星座失败，可重试销毁: %w", err)
	}
	if err := lifecycle.ReleaseNodeKernel(&constellationKernel, "constellation"); err != nil {
		return err
	}
	instance.CloseClients()
	constellationentity.ConstellationInstance = nil
	configs.TopConfiguration.StartTopologyParams = constellationPreviousParams
	constellationPreviousParams = nil
	lifecycle.SetConstellationFailure("")
	return nil
}
