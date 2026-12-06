package fs

import (
	"fmt"
	"io"
	"os"
)

func ReadFile(fileName string) (string, error) {
	var bytesContent []byte
	file, err := os.Open(fileName)
	defer func() {
		errClose := file.Close()
		if err == nil {
			err = errClose
		}
	}()
	if err != nil {
		return "", fmt.Errorf("open file %s failed due to %v\n", fileName, err)
	}
	bytesContent, err = io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("read file %s failed due to %v\n", fileName, err)
	}
	stringContent := string(bytesContent)
	return stringContent, nil
}

// WriteStringIntoFile 将 strings 写入到文件之中
func WriteStringIntoFile(filePath string, content string) (err error) {
	fileHandle, err := os.OpenFile(filePath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		return fmt.Errorf("WriteStringsIntoFile: %w", err)
	}
	defer func() {
		closeErr := fileHandle.Close()
		if err == nil {
			err = closeErr
		}
	}()
	// 进行实际的内容的写入
	_, err = fileHandle.WriteString(content)
	if err != nil {
		return fmt.Errorf("WriteStringsIntoFile: %w", err)
	}
	return nil
}

func CopyFileSmall(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}
