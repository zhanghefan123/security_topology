package nodeconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const NetworkReadyFile = "network-ready.json"

const (
	NetworkStartupStatic        = "static"
	NetworkStartupConstellation = "constellation"
)

// NetworkStartup 统一启动屏障；星座只列出初始星间接口，不等待动态星地接口。
type NetworkStartup struct {
	Mode               string             `json:"mode"`
	RunID              string             `json:"run_id"`
	WaitTimeoutSeconds int                `json:"wait_timeout_seconds"`
	Interfaces         []StartupInterface `json:"interfaces"`
}

type StartupInterface struct {
	Name string `json:"name"`
	IPv4 string `json:"ipv4"`
}

// PublishNetworkReady 在网络配置全部成功后原子发布；旧文件由 run_id 隔离。
func PublishNetworkReady(nodeDir, name, runID string) error {
	data, err := json.Marshal(struct {
		RunID string `json:"run_id"`
		Name  string `json:"name"`
	}{runID, name})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(nodeDir, ".network-ready-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Chmod(f.Name(), 0644); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(nodeDir, NetworkReadyFile))
}
