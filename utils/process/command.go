package process

import (
	"fmt"
	"os"
	"os/exec"
)

// Command execute command
func Command(start string, args []string) error {
	return Run(exec.Command(start, args...))
}

// Run 执行由 exec.Command 创建的命令，保留调用者设置的 Dir 和原有日志策略。
func Run(cmd *exec.Cmd) error {
	if taskLogging != nil {
		return RunTask(cmd, cmd.Args[0])
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("execute command failed with error: %v", err)
	}
	return nil
}

func CommandWithResult(start string, args []string) (string, error) {
	cmd := exec.Command(start, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("execute %q failed: %w (output: %s)", start, err, output)
	}
	return string(output), nil
}
