package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"

	"zhanghefan123/security_topology/cmd/fabric"
	"zhanghefan123/security_topology/cmd/http_service"
	"zhanghefan123/security_topology/cmd/images"
	"zhanghefan123/security_topology/cmd/online_securest_path"
	"zhanghefan123/security_topology/cmd/root"
	"zhanghefan123/security_topology/cmd/sec_path_mab_topology"
	"zhanghefan123/security_topology/cmd/test"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/logger"
	fsutil "zhanghefan123/security_topology/utils/fs"
	"zhanghefan123/security_topology/utils/process"
	"zhanghefan123/security_topology/utils/terminal"
)

func main() {
	rootCmd := root.CreateRootCmd()
	var logLevel string
	rootCmd.PersistentFlags().StringVar(&logLevel, "log-level", "", "Host log level: debug, info, warn, error (overrides logging.level)")
	rootCmd.SilenceErrors = true
	rootCmd.SilenceUsage = true
	rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if err := configs.InitLocalConfigWithLogLevel(logLevel); err != nil {
			return err
		}
		if cmd.Name() == "http_service" {
			terminal.SetEnabled(false)
			if err := process.ConfigureTaskLogging(configs.TopConfiguration.Logging); err != nil {
				return err
			}
		}
		return PrepareWorks()
	}
	httpServiceCmd := http_service.CreateHttpServiceCmd()
	imagesCmd := images.CreateImagesCmd()
	testCmd := test.CreateTestCommand()
	fabricCmd := fabric.CreateFabricCmd()
	onlineSecurestPathCommand := online_securest_path.CreateOnlineSecurestPathCmd()
	createSecPathTopologyCommand := sec_path_mab_topology.CreateSecPathMabTopologyCommand()
	rootCmd.AddCommand(createSecPathTopologyCommand)
	rootCmd.AddCommand(httpServiceCmd)
	rootCmd.AddCommand(imagesCmd)
	rootCmd.AddCommand(testCmd)
	rootCmd.AddCommand(fabricCmd)
	rootCmd.AddCommand(onlineSecurestPathCommand)
	err := rootCmd.Execute()
	if err != nil {
		logger.GetLogger("MAIN").Error(err)
		os.Exit(1)
	}
}

// PrepareWorks 准备工作
func PrepareWorks() error {
	// Configuration and logging are initialized by the root pre-run hook.
	// 在 windows 下肯定不会使用到
	if runtime.GOOS == "windows" {
		logger.GetLogger("MAIN").Debug("windows don't need to allocate permission")
	} else {
		// 1. 然后为 gotty 文件分配可执行权限
		err := AssignPermissionToGotty()
		if err != nil {
			return fmt.Errorf("assign permission to gotty failed: %w", err)
		}
		// 2. 然后为 chainmakerCryptoGen 分配可执行权限
		err = AssignPermissionToCryptoGen()
		if err != nil {
			return fmt.Errorf("assign permission to crypto gen failed: %w", err)
		}
	}
	// 进行配置的打印
	if logger.DebugEnabled() {
		terminal.PrintConfiguration(configs.TopConfiguration.PathConfig)
	}
	return nil
}

func AssignPermissionToGotty() error {
	gottyFilePath := configs.TopConfiguration.PathConfig.GottyPath
	err := fsutil.AddExecutePermission(gottyFilePath)
	if err != nil {
		return fmt.Errorf("add execute permission to %s failed, err:%w", gottyFilePath, err)
	}
	return nil
}

func AssignPermissionToCryptoGen() error {
	cryptoGenProjectPath := configs.TopConfiguration.PathConfig.ChainmakerCryptoGenProjectPath
	if cryptoGenProjectPath != "" {
		cryptoGenBinPath := filepath.Join(cryptoGenProjectPath, "bin/chainmaker-cryptogen")
		err := fsutil.AddExecutePermission(cryptoGenBinPath)
		if err != nil {
			return fmt.Errorf("add execute permission to %s failed, err:%w", cryptoGenBinPath, err)
		}
	}
	return nil
}
