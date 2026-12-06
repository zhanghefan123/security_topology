package fs

import (
	"fmt"
	"os"
	"path/filepath"
)

// MakeReadableTree 为运行产物补齐公共读取权限，目录另加遍历权限；不跟随符号链接。
// 回调先修改目录再读取子项，可修复 sudo 创建的 0700 目录；写权限保持原样。
func MakeReadableTree(root string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		mode := info.Mode() | 0444
		if entry.IsDir() {
			mode |= 0111
		}
		if mode == info.Mode() {
			return nil
		}
		if err := os.Chmod(path, mode); err != nil {
			return fmt.Errorf("make runtime path readable %s: %w", path, err)
		}
		return nil
	})
}

// MkdirReadable 创建公共可遍历目录，并显式 chmod，避免进程 umask 收紧权限。
// 仅修改传入目录；中间目录由调用方指定边界后统一处理。
func MkdirReadable(path string) error {
	if err := os.MkdirAll(path, 0755); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("runtime directory must not be a symlink: %s", path)
	}
	mode := info.Mode() | 0555
	if mode == info.Mode() {
		return nil
	}
	return os.Chmod(path, mode)
}

// AddExecutePermission 为文件添加可执行的权限
func AddExecutePermission(filePath string) error {
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("cannot add execute permission to file %s, because %w", filePath, err)
	}
	err = os.Chmod(filePath, fileInfo.Mode()|0111) // 添加可执行权限
	if err != nil {
		return fmt.Errorf("cannot add execute permission to file %s, because %w", filePath, err)
	}
	return nil
}
