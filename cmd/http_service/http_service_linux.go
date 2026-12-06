//go:build linux

package http_service

import (
	"fmt"
	"github.com/spf13/cobra"
	"zhanghefan123/security_topology/cmd/tools"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/services/http_server"
	"zhanghefan123/security_topology/utils/mpls"
	"zhanghefan123/security_topology/utils/network"
)

var (
	cmdHttpServiceLogger = logger.GetLogger(logger.ModuleMainCmdHttpService)
)

// CreateHttpServiceCmd http_service 命令
func CreateHttpServiceCmd() *cobra.Command {
	var httpServiceCmd = &cobra.Command{
		Use:   "http_service",
		Short: "http_service",
		Long:  "http_service",
		RunE: func(cmd *cobra.Command, args []string) error {
			return core()
		},
	}
	tools.AttachFlags(httpServiceCmd, []string{tools.FlagNameOfExperimentNumber})
	return httpServiceCmd
}

// core http_service 命令的核心
func core() error {
	// 仅 HTTP 服务启动时准备拓扑所需的内核参数；批跑启动后端时也会经过这里。
	if err := mpls.EnsureMplsModules(); err != nil {
		cmdHttpServiceLogger.Warn(err)
	}
	if err := network.EnsureHostNetworkDefaults(); err != nil {
		cmdHttpServiceLogger.Warn(err)
	} else {
		cmdHttpServiceLogger.Info("host network configured: wmem_max=167772160 wmem_default=167772160 rmem_max=167772160 rmem_default=167772160 netdev_max_backlog=8192")
	}

	router := http_server.InitRouter()
	address := fmt.Sprintf(":%s", configs.TopConfiguration.BackendServiceConfig.HttpListenPort)
	cmdHttpServiceLogger.WithField("address", address).Info("starting HTTP service")
	err := router.Run(address)
	if err != nil {
		return fmt.Errorf("HTTP service failed: %w", err)
	}
	return nil
}
