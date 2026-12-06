package topology

import (
	"fmt"
	"zhanghefan123/security_topology/modules/entities/types"
)

type RatioDistribution struct {
	Start int `json:"start"` // 起始值
	End   int `json:"end"`   // 结束值
}

type MaliciousParams struct {
	CorruptRatio              RatioDistribution `json:"corrupt_ratio"`
	CorruptSpecialPacketRatio RatioDistribution `json:"corrupt_special_packet_ratio"`
}

type SpecialParams struct {
	InnerRouterType int             `json:"inner_router_type,omitempty"` // 仅检查旧输入；运行时不再区分节点角色。
	MaliciousParams MaliciousParams `json:"malicious_params"`            // 恶意参数
}

type NodeParam struct {
	Index         int           `json:"index"`
	Type          string        `json:"type"`
	X             float64       `json:"x"`
	Y             float64       `json:"y"`
	SpecialParams SpecialParams `json:"special_params"`
	// Nil preserves legacy defaults; explicit false must survive save/reload.
	EnablePathValidation *bool `json:"enable_path_validation,omitempty"`
	EnableSecPathMab     *bool `json:"enable_sec_path_mab,omitempty"`
}

func ResolveNodeNameWithNodeParam(nodeParam *NodeParam) (string, error) {
	nodeType, err := types.ResolveNodeType(nodeParam.Type)
	if err != nil {
		return "", fmt.Errorf("resolve node type failed, %s", err.Error())
	}
	nodeName := fmt.Sprintf("%s-%d", nodeType.String(), nodeParam.Index)
	return nodeName, nil
}

func (n NodeParam) IsRouter() bool {
	return n.Type == "Router" || n.Type == "LirNode"
}

func (n NodeParam) PathValidationEnabled() bool {
	if n.EnablePathValidation != nil {
		return *n.EnablePathValidation
	}
	return n.Type == "LirNode" // Compatibility input, no separate runtime implementation.
}

func (n NodeParam) SecPathMabEnabled(defaultEnabled bool) bool {
	if !n.PathValidationEnabled() {
		return false
	}
	if n.EnableSecPathMab != nil {
		return *n.EnableSecPathMab
	}
	return defaultEnabled
}

func (n NodeParam) ValidateRouterOptions() error {
	if !n.IsRouter() {
		if n.EnablePathValidation != nil || n.EnableSecPathMab != nil {
			return fmt.Errorf("router options are not supported by %s-%d", n.Type, n.Index)
		}
		return nil
	}
	if n.EnableSecPathMab != nil && *n.EnableSecPathMab && !n.PathValidationEnabled() {
		return fmt.Errorf("%s-%d: SEC_PATH_MAB requires path validation", n.Type, n.Index)
	}
	if n.PathValidationEnabled() {
		if n.SpecialParams.InnerRouterType != 0 && n.SpecialParams.InnerRouterType != 2 {
			return fmt.Errorf("%s-%d: inner_router_type is retired; regenerate the topology", n.Type, n.Index)
		}
		for _, ratio := range []RatioDistribution{n.SpecialParams.MaliciousParams.CorruptRatio, n.SpecialParams.MaliciousParams.CorruptSpecialPacketRatio} {
			if ratio.Start != 0 || ratio.End != 0 {
				return fmt.Errorf("%s-%d: node faults are retired; configure forward_fault/reverse_fault on edges", n.Type, n.Index)
			}
		}
	}
	return nil
}
