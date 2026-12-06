package startup

import (
	"bytes"
	"encoding/json"
	"fmt"

	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/services/http_server/params/network"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

// mergeTopologyDefaults 为 Web 和实验入口校验图并复制默认配置，不执行单位转换。
func mergeTopologyDefaults(defaults *StartTopologyParams, graph *topologyparams.TopologyParams) (*StartTopologyParams, error) {
	if defaults == nil {
		return nil, fmt.Errorf("default topology execution configuration is not loaded")
	}
	if graph == nil || len(graph.Nodes) == 0 {
		return nil, fmt.Errorf("topology must contain at least one node")
	}
	nodes := make(map[string]struct{}, len(graph.Nodes))
	for _, node := range graph.Nodes {
		if graph.Protocols != nil && node.IsRouter() {
			// Explicit topology-wide selection supersedes legacy node switches.
			node.EnablePathValidation, node.EnableSecPathMab = nil, nil
		}
		if err := node.ValidateRouterOptions(); err != nil {
			return nil, err
		}
		if node.Index <= 0 {
			return nil, fmt.Errorf("node index must be positive: %s_%d", node.Type, node.Index)
		}
		if _, err := types.ResolveNodeType(node.Type); err != nil {
			return nil, fmt.Errorf("invalid node type: %w", err)
		}
		name := fmt.Sprintf("%s_%d", node.Type, node.Index)
		if _, exists := nodes[name]; exists {
			return nil, fmt.Errorf("duplicate node: %s", name)
		}
		nodes[name] = struct{}{}
	}
	for _, link := range graph.Links {
		if link.LinkType != "access" && link.LinkType != "backbone" {
			return nil, fmt.Errorf("unsupported link type: %s", link.LinkType)
		}
		for _, endpoint := range []topologyparams.NodeParam{link.SourceNode, link.TargetNode} {
			name := fmt.Sprintf("%s_%d", endpoint.Type, endpoint.Index)
			if _, exists := nodes[name]; !exists {
				return nil, fmt.Errorf("link references unknown node: %s", name)
			}
		}
	}
	encoded, err := json.Marshal(defaults)
	if err != nil {
		return nil, fmt.Errorf("copy topology defaults: %w", err)
	}
	merged := &StartTopologyParams{}
	if err := json.Unmarshal(encoded, merged); err != nil {
		return nil, fmt.Errorf("decode topology defaults: %w", err)
	}
	// Both entries create a regular topology. Shared defaults may select the
	// constellation-only SRv6 controller; inherit static routing here instead.
	// Keep defaults untouched for later constellation starts. Experiment
	// overrides are applied after this merge, so explicit modes remain explicit.
	if merged.NetworkConfig.SRv6RoutingMode == network.SRv6Controller {
		merged.NetworkConfig.SRv6RoutingMode = network.SRv6Static
	}
	merged.TopologyParams.Nodes = append([]topologyparams.NodeParam{}, graph.Nodes...)
	merged.TopologyParams.Links = append([]topologyparams.LinkParam{}, graph.Links...)
	if graph.Protocols != nil {
		selection := *graph.Protocols
		merged.NetworkConfig.Protocols = &selection
	}
	return merged, nil
}

// Objects merge recursively; arrays replace as a whole. Matching the serialized
// schema exactly rejects misspellings/case aliases instead of ignoring them.
func mergeExecutionObject(base, patch map[string]json.RawMessage, prefix string) error {
	for key, value := range patch {
		field := prefix + key
		original, known := base[key]
		if !known || field == "block_chain_params.basic_block_chain_params.BlockchainType" {
			return fmt.Errorf("unsupported execution override: %s", field)
		}
		if err := rejectOverrideNull(value, field); err != nil {
			return err
		}
		original = bytes.TrimSpace(original)
		if len(original) > 0 && original[0] == '{' {
			var childBase, childPatch map[string]json.RawMessage
			if err := json.Unmarshal(original, &childBase); err != nil {
				return err
			}
			if err := json.Unmarshal(value, &childPatch); err != nil {
				return fmt.Errorf("override %s must be an object", field)
			}
			if err := mergeExecutionObject(childBase, childPatch, field+"."); err != nil {
				return err
			}
			encoded, err := json.Marshal(childBase)
			if err != nil {
				return err
			}
			base[key] = encoded
		} else {
			base[key] = append(json.RawMessage(nil), value...)
		}
	}
	return nil
}

func rejectOverrideNull(value json.RawMessage, field string) error {
	var decoded interface{}
	if err := json.Unmarshal(value, &decoded); err != nil {
		return fmt.Errorf("invalid JSON in override %s", field)
	}
	var check func(interface{}) bool
	check = func(value interface{}) bool {
		switch v := value.(type) {
		case nil:
			return false
		case map[string]interface{}:
			for _, item := range v {
				if !check(item) {
					return false
				}
			}
		case []interface{}:
			for _, item := range v {
				if !check(item) {
					return false
				}
			}
		}
		return true
	}
	if !check(decoded) {
		return fmt.Errorf("override %s must not contain null; omit a field to inherit its default", field)
	}
	return nil
}
