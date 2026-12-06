package types

// NetworkNodeType_Satellite is the canonical application type. Keep the protobuf
// wire numbers unchanged: old NormalSatellite (0) and LiRSatellite (13) are input aliases.
const NetworkNodeType_Satellite NetworkNodeType = NetworkNodeType_NormalSatellite

func IsSatellite(nodeType NetworkNodeType) bool {
	return nodeType == NetworkNodeType_Satellite || nodeType == NetworkNodeType_LiRSatellite
}

func NormalizeNodeType(nodeType NetworkNodeType) NetworkNodeType {
	if IsSatellite(nodeType) {
		return NetworkNodeType_Satellite
	}
	return nodeType
}

// NodeTypeName returns application names without changing legacy protobuf descriptors.
func NodeTypeName(nodeType NetworkNodeType) string {
	if IsSatellite(nodeType) {
		return "Satellite"
	}
	return nodeType.String()
}
