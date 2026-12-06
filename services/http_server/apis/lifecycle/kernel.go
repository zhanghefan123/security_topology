package lifecycle

import (
	"fmt"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/utils/pvm"
)

// AcquireNodeKernel uses the generated runtime flags, the same ones consumed
// by Python bootstrap. Call after Init, before starting any node container,
// while holding the lifecycle write lock.
func AcquireNodeKernel(lease *pvm.Lease, operation string, percent int, groups ...[]*node.AbstractNode) error {
	for _, nodes := range groups {
		for _, abstract := range nodes {
			if abstract == nil {
				return fmt.Errorf("检查 pvm 需求时发现空节点")
			}
			n, err := abstract.GetNormalNodeFromAbstractNode()
			if err != nil {
				return err
			}
			if n.Config == nil || n.Config.Node["enable_native_protocols"] != "true" {
				continue
			}
			UpdateProgress(operation, "检查并加载 pvm 内核模块", percent)
			if err := lease.EnsureLoaded(configs.TopConfiguration.PathConfig.PVMModuleFile); err != nil {
				return fmt.Errorf("节点 %s 需要 pvm: %w", n.ContainerName, err)
			}
			if lease.Owned() {
				logger.GetLogger("PVM").Info("本次仿真已加载 pvm，销毁并清理完成后自动卸载")
			} else {
				logger.GetLogger("PVM").Info("复用已加载的 pvm，由原加载方负责卸载")
			}
			return nil
		}
	}
	return nil
}

func ReleaseNodeKernel(lease *pvm.Lease, operation string) error {
	if !lease.Owned() {
		return nil
	}
	UpdateProgress(operation, "卸载 pvm 内核模块", 99)
	if err := lease.Release(); err != nil {
		return fmt.Errorf("节点已清理，但 pvm 卸载失败，请重试销毁: %w", err)
	}
	logger.GetLogger("PVM").Info("本次仿真的 pvm 已卸载，保留 pvm.ko 文件")
	return nil
}
