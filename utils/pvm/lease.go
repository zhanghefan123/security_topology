// Package pvm manages modules loaded by one simulation lifecycle. It never
// deletes the .ko file or force-unloads a module borrowed from another owner.
package pvm

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type moduleSystem interface {
	loaded() (bool, error)
	load(string) error
	unload() error
}

// Lease must be used under the backend simulation lifecycle lock. A failed
// cleanup retains ownership so an explicit stop can retry safely.
type Lease struct {
	owned  bool
	system moduleSystem
}

func (l *Lease) host() moduleSystem {
	if l.system == nil {
		l.system = hostSystem{}
	}
	return l.system
}

func (l *Lease) Owned() bool { return l.owned }

func (l *Lease) EnsureLoaded(file string) error {
	loaded, err := l.host().loaded()
	if err != nil {
		return err
	}
	if loaded {
		return nil // Keep pre-existing modules owned by their original loader.
	}
	if err := l.host().load(file); err != nil {
		return err
	}
	l.owned = true
	loaded, err = l.host().loaded()
	if err != nil {
		return err
	}
	if !loaded {
		return fmt.Errorf("insmod 完成后未发现 /sys/module/pvm，请检查模块文件与内核日志")
	}
	return nil
}

// Release is called only after all simulation workers, containers and links
// have been removed. Ordinary traffic completion must not release this lease.
func (l *Lease) Release() error {
	if !l.owned {
		return nil
	}
	loaded, err := l.host().loaded()
	if err != nil {
		return err
	}
	if loaded {
		if err := l.host().unload(); err != nil {
			return err
		}
	}
	l.owned = false
	return nil
}

type hostSystem struct{}

func (hostSystem) loaded() (bool, error) {
	if runtime.GOOS != "linux" {
		return false, fmt.Errorf("pvm 内核模块只能在运行容器的 Linux 宿主机上加载")
	}
	_, err := os.Stat("/sys/module/pvm")
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("检查 pvm 加载状态: %w", err)
	}
	return true, nil
}

func (hostSystem) load(file string) error {
	if file == "" || !filepath.IsAbs(file) {
		return fmt.Errorf("请配置 paths.pvm_module_file 为 pvm.ko 的宿主机路径")
	}
	info, err := os.Stat(file)
	if err != nil {
		return fmt.Errorf("读取 pvm 模块 %s: %w；请先编译与宿主机内核匹配的 pvm.ko", file, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("pvm 模块路径不是普通文件: %s", file)
	}
	return run("insmod", file)
}

func (hostSystem) unload() error { return run("rmmod", "pvm") }

func run(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	executable := name
	if os.Geteuid() != 0 {
		executable = "sudo"
		args = append([]string{"-n", "--", name}, args...)
	}
	output, err := exec.CommandContext(ctx, executable, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s pvm 失败: %w (%s)；请检查内核版本、模块占用及 root/免密 sudo 权限", name, err, strings.TrimSpace(string(output)))
	}
	return nil
}
