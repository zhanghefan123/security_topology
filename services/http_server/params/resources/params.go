package resources

type Params struct {
	Enabled     bool    `json:"enabled" mapstructure:"enabled"`
	CpuLimit    float64 `json:"cpu_limit" mapstructure:"cpu_limit_cores"`
	MemoryLimit float64 `json:"memory_limit" mapstructure:"memory_limit_mib"`
}
