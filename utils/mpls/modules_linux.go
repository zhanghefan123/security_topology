//go:build linux

package mpls

import (
	"fmt"
	"os"
	"os/exec"

	"zhanghefan123/security_topology/modules/logger"
)

const (
	mplsSysctlDir      = "/proc/sys/net/mpls"
	mplsPlatformLabels = "/proc/sys/net/mpls/platform_labels"
)

var mplsLogger = logger.GetLogger(logger.ModuleMpls)

// requiredModules 路由器容器创建所需的 MPLS 相关内核模块。
// mpls_router 是必须的, mpls_gso / mpls_iptunnel 为可选增强, 与 color_r1.sh 保持一致。
var requiredModules = []string{
	"mpls_router",
	"mpls_gso",
	"mpls_iptunnel",
}

// EnsureMplsModules 检查 MPLS 内核模块是否已加载, 未加载则尝试 modprobe 加载。
// 需要以 root 权限运行 (例如 `sudo ./cmd http_service`)。
// 返回 error 表示宿主机内核不支持 MPLS (通常为 CONFIG_MPLS 未开启), 此时 router 容器将无法创建。
func EnsureMplsModules() error {
	if !isMplsAvailable() {
		mplsLogger.Infof("MPLS kernel module not loaded, trying to load...")
		for _, mod := range requiredModules {
			if err := loadModule(mod); err != nil {
				mplsLogger.Warnf("failed to load kernel module %s: %v", mod, err)
			}
		}
	}

	if !isMplsAvailable() {
		return fmt.Errorf("MPLS kernel support unavailable (%s missing); "+
			"router containers will fail to start — run `modprobe mpls_router` or use a kernel with CONFIG_MPLS enabled", mplsSysctlDir)
	}

	mplsLogger.Infof("MPLS kernel module loaded")

	// 设置 platform_labels, 与 color_r1.sh 保持一致; 失败仅告警, 因为容器创建时 Docker 也会尝试设置
	if err := os.WriteFile(mplsPlatformLabels, []byte("1048575"), 0644); err != nil {
		mplsLogger.Warnf("failed to set %s: %v", mplsPlatformLabels, err)
	}
	return nil
}

func isMplsAvailable() bool {
	info, err := os.Stat(mplsSysctlDir)
	return err == nil && info.IsDir()
}

func loadModule(name string) error {
	output, err := exec.Command("modprobe", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("modprobe %s failed: %v: %s", name, err, output)
	}
	return nil
}
