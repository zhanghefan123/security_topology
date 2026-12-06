package fabric

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/utils/process"
)

var (
	cmdFabricLogger = logger.GetLogger(logger.ModuleMainCmdFabric)
)

func CreateFabricCmd() *cobra.Command {
	var fabricCmd = &cobra.Command{
		Use:   "fabric",
		Short: "fabric",
		Long:  "fabric",
		Run: func(cmd *cobra.Command, args []string) {
			cmdFabricLogger.Infof("start fabric command")
			err := core()
			if err != nil {
				fmt.Printf("start fabric error: %v\n", err)
			}
		},
	}
	return fabricCmd
}

func core() error {
	testNetworkPath := configs.TopConfiguration.PathConfig.FabricNetworkPath
	// 保留当前两次诊断命令，仅设置子进程工作目录，不修改主进程的目录。
	for _, stage := range []string{"channel", "chaincode"} {
		command := exec.Command("bash", "-l", "-c", "echo $PATH")
		command.Dir = testNetworkPath
		if err := process.Run(command); err != nil {
			return fmt.Errorf("start install %s failed: %w", stage, err)
		}
	}
	directory, _ := os.Getwd()
	fmt.Printf("current directory: %s\n", directory)
	return nil
}
