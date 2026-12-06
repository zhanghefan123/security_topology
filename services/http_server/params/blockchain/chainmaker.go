package blockchain

import (
	"fmt"
	"time"
)

type ChainMakerParams struct {
	P2pStartPort    int    `json:"p2p_start_port" mapstructure:"p2p_base_port"`
	RpcStartPort    int    `json:"rpc_start_port" mapstructure:"rpc_base_port"`
	LogLevel        string `json:"log_level" mapstructure:"log_level"`
	VmGoRuntimePort int    `json:"vm_go_runtime_port" mapstructure:"vm_go_runtime_port"`
	VmGoEnginePort  int    `json:"vm_go_engine_port" mapstructure:"vm_go_engine_port"`

	EnableDefence   bool `json:"enable_defence" mapstructure:"defence_enabled"`
	CheckDdosPeriod int  `json:"check_ddos_period_ms" mapstructure:"ddos_check_interval_ms"`

	BlocksPerProposer     int  `json:"blocks_per_proposer" mapstructure:"blocks_per_proposer"`              // 正常轮换的区块高度间隔。
	TimeoutPropose        int  `json:"timeout_propose" mapstructure:"TBFT_propose_timeout"`                 // Seconds.
	TimeoutProposeOptimal int  `json:"timeout_propose_optimal" mapstructure:"TBFT_propose_timeout_optimal"` // Milliseconds.
	ProposeOptimal        bool `json:"propose_optimal" mapstructure:"TBFT_propose_optimal"`
	EnableBlackList       bool `json:"enable_blacklist" mapstructure:"blacklist_enabled"`

	// Deprecated: accepted for compatibility; runtime output uses paths.generated_configs_dir.
	ChainMakerBuild   string `json:"chainmaker_build" mapstructure:"build_dir"`
	TemplatesFilePath string `json:"templates_file_path" mapstructure:"templates_dir"`

	ResendSync     bool `json:"resend_sync" mapstructure:"sync_resend_enabled"`
	TickIntervalMs int  `json:"tick_interval_ms" mapstructure:"tick_interval_ms"`

	BatchSizeFromOneNode int `json:"batch_size_from_one_node" mapstructure:"per_node_batch_size"`

	BlockReqTimeout int `json:"block_req_timeout" mapstructure:"block_request_timeout"`
	BlockIntervalMs int `json:"block_interval_ms" mapstructure:"block_interval_ms"`
	BlockTxCapacity int `json:"block_tx_capacity" mapstructure:"block_transaction_capacity"`
}

// ValidateTBFT 在生成链配置前检查提议者轮换间隔和超时，保持既有 HTTP 字段及单位。
func (p ChainMakerParams) ValidateTBFT() error {
	// TBFT 使用 ParseUint(value, 10, 32) 读取此配置，并拒绝零值。
	if p.BlocksPerProposer <= 0 || uint64(p.BlocksPerProposer) > uint64(1<<32-1) {
		return fmt.Errorf("blockchain.chainmaker.blocks_per_proposer must be in 1..4294967295")
	}
	for _, field := range []struct {
		name  string
		value int
		unit  string
	}{
		{"TBFT_propose_timeout", p.TimeoutPropose, "s"},
		{"TBFT_propose_timeout_optimal", p.TimeoutProposeOptimal, "ms"},
	} {
		if field.value <= 0 {
			return fmt.Errorf("blockchain.chainmaker.%s must be greater than zero (unit: %s)", field.name, field.unit)
		}
		if _, err := time.ParseDuration(fmt.Sprintf("%d%s", field.value, field.unit)); err != nil {
			return fmt.Errorf("blockchain.chainmaker.%s: %w", field.name, err)
		}
	}
	return nil
}
