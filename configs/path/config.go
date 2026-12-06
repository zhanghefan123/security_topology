package path

import (
	"fmt"
	"path/filepath"
)

type PathConfig struct {
	ResourcesPath                  string `mapstructure:"resources_dir"`
	TopologiesDir                  string `mapstructure:"topologies_dir"`
	ConfigGeneratePath             string `mapstructure:"generated_configs_dir"`
	GottyPath                      string `mapstructure:"gotty_executable"`
	PVMModuleFile                  string `mapstructure:"pvm_module_file"`
	TemplatesFilePath              string `mapstructure:"templates_dir"`
	ChainmakerGoProjectPath        string `mapstructure:"chainmaker_project_dir"`
	ChainmakerCryptoGenProjectPath string `mapstructure:"chainmaker_cryptogen_dir"`
	FiscoBcosProjectPath           string `mapstructure:"fisco_bcos_project_dir"`
	FiscoBcosExamplePath           string `mapstructure:"fisco_bcos_example_dir"`
	FiscoBcosConsolePath           string `mapstructure:"fisco_bcos_console_dir"`
	FabricProjectPath              string `mapstructure:"fabric_project_dir"`
	FabricSamplesPath              string `mapstructure:"fabric_samples_dir"`
	FabricNetworkPath              string `mapstructure:"fabric_network_dir"`
}

// ConvertToAbsPath 将可能的相对路径全部转换为绝对路径
func (pathConfig *PathConfig) ConvertToAbsPath() error {
	var err error
	if !filepath.IsAbs(pathConfig.TopologiesDir) {
		pathConfig.TopologiesDir, err = filepath.Abs(pathConfig.TopologiesDir)
		if err != nil {
			return fmt.Errorf("get absolute path of topologies dir: %w", err)
		}
	}
	if !(filepath.IsAbs(pathConfig.GottyPath)) {
		pathConfig.GottyPath, err = filepath.Abs(pathConfig.GottyPath)
		if err != nil {
			return fmt.Errorf("get absolute path of gotty error: %w", err)
		}
	}
	if !(filepath.IsAbs(pathConfig.ResourcesPath)) {
		pathConfig.ResourcesPath, err = filepath.Abs(pathConfig.ResourcesPath)
		if err != nil {
			return fmt.Errorf("get absolute path of resources path: %w", err)
		}
	}
	if !(filepath.IsAbs(pathConfig.ConfigGeneratePath)) {
		pathConfig.ConfigGeneratePath, err = filepath.Abs(pathConfig.ConfigGeneratePath)
		if err != nil {
			return fmt.Errorf("get absolute path of config generate path: %w", err)
		}
	}
	if pathConfig.PVMModuleFile == "" {
		pathConfig.PVMModuleFile = filepath.Join(pathConfig.ResourcesPath, "..", "..", "path_validation_module", "pvm.ko")
	}
	pathConfig.PVMModuleFile, err = filepath.Abs(pathConfig.PVMModuleFile)
	if err != nil {
		return fmt.Errorf("get absolute path of pvm module: %w", err)
	}
	return nil
}
