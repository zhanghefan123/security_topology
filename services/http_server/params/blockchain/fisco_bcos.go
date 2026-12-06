package blockchain

import "fmt"

// FiscoBcosParams maps supported settings to the official v3.15.5 config files.
// Experimental PBFT and block-sync switches are deliberately not accepted.
type FiscoBcosParams struct {
	ProjectPath       string `json:"project_path" mapstructure:"project_path"`
	ExamplePath       string `json:"example_path" mapstructure:"example_path"`
	ConsolePath       string `json:"console_path" mapstructure:"console_path"`
	P2pStartPort      int    `json:"p2p_start_port" mapstructure:"p2p_base_port"`
	RpcStartPort      int    `json:"rpc_start_port" mapstructure:"rpc_base_port"`
	LeaderPeriod      int    `json:"leader_period" mapstructure:"leader_period"`
	CheckpointTimeout int    `json:"checkpoint_timeout" mapstructure:"checkpoint_timeout"`
	MinSealTime       int    `json:"min_seal_time" mapstructure:"minimum_seal_time"`
	PipelineSize      int    `json:"pipeline_size" mapstructure:"pipeline_size"`
	LogLevel          string `json:"log_level" mapstructure:"log_level"`
	BlockTxCountLimit int    `json:"block_tx_count_limit" mapstructure:"block_transaction_count_limit"`
}

func (p *FiscoBcosParams) Validate() error {
	if p.LeaderPeriod < 1 || p.BlockTxCountLimit < 1 {
		return fmt.Errorf("FISCO leader_period and block_tx_count_limit must be positive")
	}
	if p.MinSealTime < 1 || p.MinSealTime > 600000 {
		return fmt.Errorf("FISCO min_seal_time must be between 1 and 600000 ms")
	}
	if p.CheckpointTimeout < 3000 || p.PipelineSize < 50 {
		return fmt.Errorf("FISCO v3.15.5 requires checkpoint_timeout >= 3000 ms and pipeline_size >= 50")
	}
	switch p.LogLevel {
	case "trace", "debug", "info", "warning", "error", "fatal":
		return nil
	default:
		return fmt.Errorf("invalid FISCO log_level %q", p.LogLevel)
	}
}
