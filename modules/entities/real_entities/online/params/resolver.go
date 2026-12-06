package params

import (
	"fmt"
	"zhanghefan123/security_topology/modules/entities/real_entities/online/types"
)

// ResolveSimNodeType 进行节点类型的解析
func ResolveSimNodeType(typeString string) (types.SimNetworkNodeType, error) {
	switch typeString {
	case "EndHost":
		return types.SimNetworkNodeType_EndHost, nil
	case "PathValidationRouter":
		return types.SimNetworkNodeType_PathValidationRouter, nil
	}
	return types.SimNetworkNodeType(0), fmt.Errorf("cannot resolve node type %s\n", typeString)
}

// ResolveSimNodeName 进行节点类型的解析
func ResolveSimNodeName(nodeParam *SimNodeParam) (string, error) {
	nodeType, err := ResolveSimNodeType(nodeParam.Type)
	if err != nil {
		return "", fmt.Errorf("resolve node type failed, %s", err.Error())
	}
	nodeName := fmt.Sprintf("%s-%d", nodeType.String(), nodeParam.Index)
	return nodeName, nil
}
