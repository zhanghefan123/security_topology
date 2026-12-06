package tools

import (
	"fmt"
	"os/exec"
	"strings"
	"zhanghefan123/security_topology/cmd/variables"
)

func InitializeExistedImages() {
	variables.ExistedImages = make(map[string]bool)
}

// RetrieveStatus 按完整 repository:tag 匹配镜像，避免混淆别名和版本。
func RetrieveStatus() error {
	InitializeExistedImages()
	output, err := exec.Command("docker", "image", "ls", "--format", "{{.Repository}}:{{.Tag}}").Output()
	if err != nil {
		return fmt.Errorf("list docker images: %w", err)
	}
	for _, line := range strings.Split(string(output), "\n") {
		if tag := strings.TrimSpace(line); tag != "" {
			variables.ExistedImages[tag] = true
		}
	}
	for name, tags := range variables.ImageTags {
		for _, tag := range tags {
			if variables.ExistedImages[tag] {
				variables.ExistedImages[name] = true
				break
			}
		}
	}
	return nil
}
