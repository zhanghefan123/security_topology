//go:build !linux

package mpls

// EnsureMplsModules 非 Linux 平台无需 MPLS 内核模块, 直接返回 nil。
func EnsureMplsModules() error {
	return nil
}
