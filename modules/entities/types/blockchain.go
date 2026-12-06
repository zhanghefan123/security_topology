package types

// IsBlockChainType 保留现有节点分类规则，供拓扑及监控使用。
func IsBlockChainType(networkNodeType NetworkNodeType) bool {
	if networkNodeType == NetworkNodeType_ChainMakerNode {
		return true
	}
	if networkNodeType == NetworkNodeType_FabricOrderNode {
		return true
	}
	if networkNodeType == NetworkNodeType_FiscoBcosNode {
		return true
	}
	return false
}
