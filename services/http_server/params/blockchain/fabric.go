package blockchain

type FabricParams struct {
	OrderGeneralListenStartPort   int    `json:"order_general_listen_start_port" mapstructure:"orderer_listen_base_port"`
	OrderAdminListenStartPort     int    `json:"order_admin_listen_start_port" mapstructure:"orderer_admin_base_port"`
	OrderOperationListenStartPort int    `json:"order_operation_listen_start_port" mapstructure:"orderer_operations_base_port"`
	OrderStartPort                int    `json:"order_start_port" mapstructure:"orderer_base_port"`
	PeerListenStartPort           int    `json:"peer_listen_start_port" mapstructure:"peer_listen_base_port"`
	PeerChaincodeStartPort        int    `json:"peer_chaincode_start_port" mapstructure:"peer_chaincode_base_port"`
	PeerOperationStartPort        int    `json:"peer_operation_start_port" mapstructure:"peer_operations_base_port"`
	PprofOrdererStartListenPort   int    `json:"pprof_orderer_start_listen_port" mapstructure:"orderer_profiling_base_port"`
	PprofPeerStartListenPort      int    `json:"pprof_peer_start_listen_port" mapstructure:"peer_profiling_base_port"`
	EnablePprof                   bool   `json:"enable_pprof" mapstructure:"profiling_enabled"`
	EnableRoutine                 bool   `json:"enable_routine" mapstructure:"routine_enabled"`
	EnableAdvancedMessageHandler  bool   `json:"enable_advanced_message_handler" mapstructure:"advanced_message_handler_enabled"`
	EnableLeaderStepDown          bool   `json:"enable_leader_step_down" mapstructure:"leader_step_down_enabled"`
	ConsensusType                 int    `json:"consensus_type" mapstructure:"consensus_type"`
	LogLevel                      string `json:"log_level" mapstructure:"log_level"`
	EnableBroadcastDefence        bool   `json:"enable_broadcast_defence" mapstructure:"broadcast_defence_enabled"`
	DirectRemoveAttackedNode      bool   `json:"direct_remove_attacked_node" mapstructure:"remove_attacked_node_immediately"`
	SpeedCheck                    bool   `json:"speed_check" mapstructure:"speed_check_enabled"`
	FabricProjectPath             string `json:"fabric_project_path" mapstructure:"fabric_project_dir"`
	FabricSamplesPath             string `json:"fabric_samples_path" mapstructure:"fabric_samples_dir"`
	FabricNetworkPath             string `json:"fabric_network_path" mapstructure:"fabric_network_dir"`
	ForwardTimeout                int    `json:"forward_timeout" mapstructure:"forward_timeout"`
	ComplainTimeout               int    `json:"complain_timeout" mapstructure:"complaint_timeout"`
	BlockIntervalMs               int    `json:"block_interval_ms" mapstructure:"block_interval_ms"`
	SealWaitMs                    int    `json:"seal_wait_ms" mapstructure:"seal_wait_ms"`
	WithDelay                     bool   `json:"with_delay" mapstructure:"delay_enabled"`
	RequestBatchMaxCount          int    `json:"request_batch_max_count" mapstructure:"request_batch_max_count"`
	RequestBatchMaxBytes          int    `json:"request_batch_max_bytes" mapstructure:"request_batch_max_bytes"`
}
