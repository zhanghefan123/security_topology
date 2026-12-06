package path_validation

type MultipathParams struct {
	MultipathRoutingType int    `json:"multipath_routing_type" mapstructure:"routing_type"`
	ValidationTopology   string `json:"validation_topology" mapstructure:"validation_topology_name"`
	MultipathFileName    string `json:"multipath_file_name" mapstructure:"routing_table_file"`
}

type SecPathMabParams struct {
	Enabled        bool `json:"enabled" mapstructure:"enabled"`
	SecPathMabType int  `json:"sec_path_mab_type" mapstructure:"strategy_type"`
	// Derived from the submitted graph; never supplied by YAML or HTTP overrides.
	NumberOfHops           int `json:"-" mapstructure:"-"`
	NumberOfCandidatePaths int `json:"-" mapstructure:"-"`
	ExperimentType         int `json:"experiment_type" mapstructure:"experiment_type"`
}

type BasicParams struct {
	TransmissionType           int `json:"transmission_type" mapstructure:"transmission_type"`
	BfEffectiveBits            int `json:"bf_effective_bits" mapstructure:"bloom_filter_effective_bits"`
	PVFEffectiveBits           int `json:"pvf_effective_bits" mapstructure:"path_validation_field_effective_bits"`
	HashSeed                   int `json:"hash_seed" mapstructure:"hash_seed"`
	NumberOfHashFunctions      int `json:"number_of_hash_functions" mapstructure:"hash_function_count"`
	LiRSingleTimeEncodingCount int `json:"lir_single_time_encoding_count" mapstructure:"lir_encoding_count_per_operation"`
	RoutingTableType           int `json:"routing_table_type" mapstructure:"routing_table_type"`
	SelirType                  int `json:"selir_type" mapstructure:"selir_variant"`
	EpicType                   int `json:"epic_type" mapstructure:"epic_variant"`
}

type PathValidationParams struct {
	BasicConfig      BasicParams      `json:"basic_config" mapstructure:"basic"`
	MultipathConfig  MultipathParams  `json:"multipath_config" mapstructure:"multipath"`
	SecPathMabConfig SecPathMabParams `json:"sec_path_mab_config" mapstructure:"secure_path_bandit"`
}
