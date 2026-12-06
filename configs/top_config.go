package configs

import (
	"fmt"

	"github.com/spf13/viper"

	"zhanghefan123/security_topology/configs/backend_service"
	"zhanghefan123/security_topology/configs/path"
	"zhanghefan123/security_topology/modules/logger"
	"zhanghefan123/security_topology/services/http_server/params/startup"
	"zhanghefan123/security_topology/utils/network"
)

var (
	ConfigurationFilePath = "../resources/configuration.yml"
	TopConfiguration      = &TopConfig{}
	moduleConfigLogger    = logger.GetLogger(logger.ModuleConfig)
)

type TopConfig struct {
	Logging                    logger.Config
	StartTopologyParams        *startup.StartTopologyParams
	DefaultStartTopologyParams *startup.StartTopologyParams
	PathConfig                 path.PathConfig
	BackendServiceConfig       backend_service.BackendServiceConfig
}

// Configuration names are independent of the legacy HTTP JSON field names.
type configurationFile struct {
	Logging              logger.Config                        `mapstructure:"logging"`
	PathConfig           path.PathConfig                      `mapstructure:"paths"`
	BackendServiceConfig backend_service.BackendServiceConfig `mapstructure:"backend"`
	Defaults             startup.StartTopologyParams          `mapstructure:",squash"`
}

func InitLocalConfig() error { return InitLocalConfigWithLogLevel("") }

func InitLocalConfigWithLogLevel(level string) error {
	config := viper.New()
	config.SetConfigFile(ConfigurationFilePath)
	if err := config.ReadInConfig(); err != nil {
		return fmt.Errorf("read config error: %w", err)
	}
	loaded, err := decodeConfigurationFile(config)
	if err != nil {
		return err
	}
	if err := logger.Configure(loaded.Logging, level); err != nil {
		return err
	}
	prepared := &TopConfig{
		Logging:                    loaded.Logging,
		PathConfig:                 loaded.PathConfig,
		BackendServiceConfig:       loaded.BackendServiceConfig,
		DefaultStartTopologyParams: &loaded.Defaults,
	}
	if err := ProcessTopConfiguration(prepared); err != nil {
		return fmt.Errorf("process top configuration error: %w", err)
	}
	TopConfiguration = prepared
	moduleConfigLogger.Debugf("loaded default topology execution configuration")
	return nil
}

func decodeConfigurationFile(config *viper.Viper) (*configurationFile, error) {
	for _, key := range []string{"hop_count", "intermediate_nodes_per_hop", "low_packet_corruption_ratio", "high_packet_corruption_ratio"} {
		if config.IsSet("path_validation.secure_path_bandit." + key) {
			return nil, fmt.Errorf("remove path_validation.secure_path_bandit.%s: structure is derived from the topology; faults belong to edges", key)
		}
	}
	loaded := &configurationFile{Logging: logger.DefaultConfig()}
	// Reject obsolete or misspelled names rather than silently using zero values.
	if err := config.UnmarshalExact(loaded); err != nil {
		return nil, fmt.Errorf("decode configuration (use current YAML names; see configuration-naming-migration.md): %w", err)
	}
	return loaded, nil
}

// Keep source units: each start parses/converts its own copy exactly once.
func decodeDefaultStartTopologyParams(config *viper.Viper) (*startup.StartTopologyParams, error) {
	loaded, err := decodeConfigurationFile(config)
	if err != nil {
		return nil, err
	}
	return &loaded.Defaults, nil
}

// ProcessTopConfiguration prepares host-local paths and addresses only.
func ProcessTopConfiguration(topConfiguration *TopConfig) error {
	if err := topConfiguration.PathConfig.ConvertToAbsPath(); err != nil {
		return fmt.Errorf("convert to abs path error: %v", err)
	}
	localNetworkAddr, err := network.GetLocalNetworkAddr()
	if err != nil {
		return fmt.Errorf("get local network addr error: %v", err)
	}
	topConfiguration.BackendServiceConfig.LocalNetworkAddress = localNetworkAddr
	return nil
}
