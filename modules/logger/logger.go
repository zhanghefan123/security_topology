package logger

import (
	"fmt"
	"strings"
	"time"

	nested "github.com/antonfisher/nested-logrus-formatter"
	"github.com/sirupsen/logrus"
)

const (
	ModuleMainCmdFabric          = "MAIN_CMD_FABRIC"
	ModuleMainCmdHttpService     = "MAIN_CMD_HTTP_SERVICE"
	ModuleMainCmdImages          = "MAIN_CMD_IMAGES"
	ModuleMainCmdTest            = "MAIN_CMD_TEST"
	ModuleMainCmdSecPathTopology = "MAIN_CMD_SEC_PATH_TOPOLOGY"
	ModuleCmdOnlineSecurestPath  = "MODULE_CMD_ONLINE_SECUREST_PATH"
	ModuleConfig                 = "CONFIG"
	ModuleParams                 = "PARAMS"
	ModuleConstellation          = "CONSTELLATION"
	ModuleTopology               = "TOPOLOGY"
	ModuleMonitorManager         = "MONITOR_MANAGER"
	ModuleChainmakerPrepare      = "CHAINMAKER_PREPARE"
	ModuleFabricPrepare          = "FABRIC_PREPARE"
	ModuleFiscoBcosPrepare       = "FISCO_BCOS_PREPARE"
	ModuleSimulator              = "MODULE_SIMULATOR"
	ModuleMpls                   = "MPLS"
)

func init() {
	InitLogger() // 初始化日志记录器
}

func InitLogger() {
	logrus.SetLevel(logrus.InfoLevel)
	logrus.SetFormatter(&nested.Formatter{
		HideKeys:        false,
		FieldsOrder:     []string{"component"},
		TimestampFormat: "2006-01-02 15:04:05",
	})
}

// Config controls host logs only; container log levels remain independent.
type Config struct {
	Level         string `mapstructure:"level"`
	TaskDirectory string `mapstructure:"task_directory"`
	TaskMaxSizeMB int    `mapstructure:"task_max_size_mb"`
	TaskKeepFiles int    `mapstructure:"task_keep_files"`
	SlowRequestMS int    `mapstructure:"slow_request_ms"`
}

func DefaultConfig() Config {
	return Config{Level: "info", TaskDirectory: "../logs/tasks", TaskMaxSizeMB: 10, TaskKeepFiles: 20, SlowRequestMS: 2000}
}

// Configure is called once at startup, before preparing the host or serving requests.
func Configure(config Config, override string) error {
	level := config.Level
	if override != "" {
		level = override
	}
	parsed, err := logrus.ParseLevel(strings.ToLower(level))
	if err != nil {
		return fmt.Errorf("invalid logging level %q: %w", level, err)
	}
	if config.TaskDirectory == "" || config.TaskMaxSizeMB < 1 || config.TaskMaxSizeMB > 1024 || config.TaskKeepFiles < 1 || config.SlowRequestMS < 1 {
		return fmt.Errorf("invalid logging configuration: directory must be nonempty, task_max_size_mb must be 1..1024, and retention/slow threshold must be positive")
	}
	logrus.SetLevel(parsed)
	return nil
}

func DebugEnabled() bool { return logrus.IsLevelEnabled(logrus.DebugLevel) }

func SlowRequestDuration(config Config) time.Duration {
	return time.Duration(config.SlowRequestMS) * time.Millisecond
}

// GetLogger 通过输入的模块名称来获取相应的 logger
func GetLogger(ModuleName string) *logrus.Entry {
	logger := logrus.WithFields(logrus.Fields{
		"component": ModuleName,
	})
	return logger
}
