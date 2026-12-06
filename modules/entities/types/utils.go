package types

import "fmt"

// GetPrefix 根据节点类型进行前缀的获取
func GetPrefix(typ NetworkNodeType) string {
	if IsSatellite(typ) {
		return "ns"
	} else if typ == NetworkNodeType_GroundStation {
		return "gs"
	} else if typ == NetworkNodeType_EtcdService {
		return "es"
	} else if typ == NetworkNodeType_PositionService {
		return "ps"
	} else if typ == NetworkNodeType_Router {
		return "r"
	} else if typ == NetworkNodeType_ChainMakerNode {
		return "cm"
	} else if typ == NetworkNodeType_MaliciousNode {
		return "mn"
	} else if typ == NetworkNodeType_FiscoBcosNode {
		return "fb"
	} else if typ == NetworkNodeType_LirNode {
		return "ln"
	} else if typ == NetworkNodeType_FabricPeerNode {
		return "fp"
	} else if typ == NetworkNodeType_FabricOrderNode {
		return "fo"
	}
	return ""
}

// ResolveNodeType 进行节点类型的解析
func ResolveNodeType(typeString string) (*NetworkNodeType, error) {
	var result NetworkNodeType
	if typeString == "Satellite" {
		result = NetworkNodeType_Satellite
		return &result, nil
	}
	if value, ok := NetworkNodeType_value[typeString]; ok {
		result = NormalizeNodeType(NetworkNodeType(value))
		return &result, nil
	}
	return nil, fmt.Errorf("unsupported node type %q", typeString)
}
