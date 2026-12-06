package images

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"zhanghefan123/security_topology/cmd/tools"
	"zhanghefan123/security_topology/cmd/variables"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/utils/process"
)

// CreateImagesCmd 只暴露业务镜像，公共目标由统一脚本自动构建。
func CreateImagesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "images", Short: "manage application images",
		RunE: func(cmd *cobra.Command, args []string) error {
			name, operation := variables.UserSelectedImage, variables.UserSelectedOperation
			if name != variables.AllImages {
				if _, ok := variables.AvailableImages[name]; !ok {
					return fmt.Errorf("unsupported or retired image %q; available images: %v", name, variables.ImagesInBuildOrder)
				}
			}
			switch operation {
			case variables.OperationBuild, variables.OperationRebuild:
				// 直接重建并更新标签，成功前不删除旧镜像或清理缓存。
				return buildImage(name)
			case variables.OperationRemove:
				if name == variables.AllImages {
					for i := len(variables.ImagesInBuildOrder) - 1; i >= 0; i-- {
						if err := removeImage(variables.ImagesInBuildOrder[i]); err != nil {
							return err
						}
					}
					return nil
				}
				return removeImage(name)
			default:
				return fmt.Errorf("unsupported image operation %q", operation)
			}
		},
	}
	tools.AttachFlags(cmd, []string{tools.FlagNameOfImageName, tools.FlagNameOfOperationType})
	return cmd
}

func buildImage(name string) error {
	script, err := filepath.Abs(filepath.Join("..", "images", "build.sh"))
	if err != nil {
		return err
	}
	args := []string{script, name}
	paths := configs.TopConfiguration.PathConfig
	if name == variables.ImageNameChainMaker || name == variables.AllImages {
		project, err := filepath.Abs(paths.ChainmakerGoProjectPath)
		if err != nil {
			return err
		}
		args = append(args, "--chainmaker-context", filepath.Dir(project))
	}
	if name == variables.ImageNameFabricPeer || name == variables.ImageNameFabricOrder || name == variables.AllImages {
		args = append(args, "--fabric-context", paths.FabricProjectPath)
	}
	if name == variables.ImageNameFiscoBcos || name == variables.AllImages {
		args = append(args, "--fisco-context", paths.FiscoBcosProjectPath)
	}
	if err := process.Command("bash", args); err != nil {
		return fmt.Errorf("build image %s: %w", name, err)
	}
	return nil
}

func removeImage(name string) error {
	if err := tools.RetrieveStatus(); err != nil {
		return err
	}
	for _, tag := range variables.ImageTags[name] {
		if !variables.ExistedImages[tag] {
			continue
		}
		if err := process.Command("docker", []string{"rmi", tag}); err != nil {
			return fmt.Errorf("remove image %s: %w", tag, err)
		}
	}
	return nil
}
