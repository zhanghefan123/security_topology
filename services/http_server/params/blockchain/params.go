package blockchain

import (
	"zhanghefan123/security_topology/modules/entities/types"
)

// BlockChainParams 联盟链相关参数
type BlockChainParams struct {
	BasicBlockChainParmas BasicParams      `json:"basic_block_chain_params" mapstructure:"common"`
	ChainMakerParams      ChainMakerParams `json:"chain_maker_params" mapstructure:"chainmaker"`
	FabricParams          FabricParams     `json:"fabric_params" mapstructure:"fabric"`
	FiscoBcosParams       FiscoBcosParams  `json:"fisco_bcos_params" mapstructure:"fisco_bcos"`
}

func ResolveBlockChainType(blockChainTypeString string) types.ChainType {
	if blockChainTypeString == "长安链" {
		return types.ChainType_ChainMaker
	} else if blockChainTypeString == "fabric" {
		return types.ChainType_HyperledgerFabric
	} else if blockChainTypeString == "fisco-bcos" {
		return types.ChainType_FiscoBcos
	} else {
		return types.ChainType_NonChain
	}
}

type BasicParams struct {
	ConsensusThreadCount int             `json:"consensus_thread_count" mapstructure:"consensus_thread_count"`
	BlockchainTypeStr    string          `json:"blockchain_type" mapstructure:"blockchain_type"`
	BlockchainType       types.ChainType `mapstructure:"-"`
	ConsensusType        string          `json:"consensus_type" mapstructure:"consensus_type"`
	DdosWarningRate      int             `json:"ddos_warning_rate" mapstructure:"ddos_warning_threshold"`
}
