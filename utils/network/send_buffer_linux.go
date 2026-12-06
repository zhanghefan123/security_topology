//go:build linux

package network

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// EnsureHostNetworkDefaults 在创建拓扑前设置宿主机收发缓冲为 160 MiB、CPU 接收 backlog 为 8192 包。
// 调用进程需有 root 权限；仅修改当前内核运行值，不写持久化配置。
func EnsureHostNetworkDefaults() error {
	var failures []error
	for _, setting := range []string{
		"net.core.wmem_max=167772160",
		"net.core.wmem_default=167772160",
		"net.core.rmem_max=167772160",
		"net.core.rmem_default=167772160",
		"net.core.netdev_max_backlog=8192",
	} {
		output, err := exec.Command("sysctl", "-w", setting).CombinedOutput()
		if err != nil {
			failures = append(failures, fmt.Errorf("sysctl -w %s failed: %w: %s", setting, err, strings.TrimSpace(string(output))))
		}
	}
	return errors.Join(failures...)
}
