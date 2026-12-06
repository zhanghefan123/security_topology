package startup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

// ExperimentStartTopologyParams separates the generated graph from explicit
// execution overrides. Absent fields inherit server defaults; false/0 do not.
type ExperimentStartTopologyParams struct {
	TopologyParams *topologyparams.TopologyParams `json:"topology_params"`
	Overrides      map[string]json.RawMessage     `json:"overrides"`
}

func DecodeExperimentStartTopologyParams(reader io.Reader) (*ExperimentStartTopologyParams, error) {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	var request ExperimentStartTopologyParams
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode experiment request: %w", err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("experiment request must contain exactly one JSON object")
	}
	return &request, nil
}

func MergeExperimentStartTopologyParams(defaults *StartTopologyParams, request *ExperimentStartTopologyParams) (*StartTopologyParams, error) {
	if request == nil || request.TopologyParams == nil {
		return nil, fmt.Errorf("topology_params is required")
	}
	// 两个入口共用图校验与默认配置复制，不依赖 Web 请求类型。
	merged, err := mergeTopologyDefaults(defaults, request.TopologyParams)
	if err != nil {
		return nil, err
	}
	merged.TopologyParams.PerLinkDelay = request.TopologyParams.PerLinkDelay
	encoded, err := json.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("encode execution defaults: %w", err)
	}
	var base map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &base); err != nil {
		return nil, err
	}
	if _, exists := request.Overrides["topology_params"]; exists {
		return nil, fmt.Errorf("overrides.topology_params is not allowed; use topology_params")
	}
	if err := mergeExecutionObject(base, request.Overrides, ""); err != nil {
		return nil, err
	}
	encoded, err = json.Marshal(base)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(merged); err != nil {
		return nil, fmt.Errorf("invalid execution override: %w", err)
	}
	if merged.TopologyParams.PerLinkDelay < 0 || merged.ResourcesConfig.CpuLimit < 0 ||
		merged.ResourcesConfig.MemoryLimit < 0 || merged.BlockChainParams.BasicBlockChainParmas.ConsensusThreadCount < 0 {
		return nil, fmt.Errorf("delay, CPU, memory and consensus thread count must not be negative")
	}
	return merged, nil
}
