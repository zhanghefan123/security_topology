package fs

import (
	"fmt"
	"os"
	"path/filepath"
)

func ClearDir(dir string) error {
	// 读取目录下的所有内容
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	// 遍历并删除每一项
	for _, file := range files {
		filePath := filepath.Join(dir, file.Name())
		err = os.RemoveAll(filePath) // 删除文件或目录
		if err != nil {
			return err
		}
	}
	return nil
}

func IsDirExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false
		}
		return false
	}
	return info.IsDir()
}

// Generate 进行路径上的文件夹的生成
func Generate(generatePath string) error {
	if !filepath.IsAbs(generatePath) {
		generatePath, _ = filepath.Abs(generatePath)
	}
	if _, err := os.Stat(generatePath); os.IsNotExist(err) {
		err = os.MkdirAll(generatePath, os.ModePerm)
		if err != nil {
			return fmt.Errorf("mkdir failed for reason %v", err)
		}
	}
	return nil
}
