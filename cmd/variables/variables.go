package variables

const (
	ImageNameEtcd             = "etcd_service"
	ImageNameRealTimePosition = "realtime_position"
	ImageNameMaliciousNode    = "malicious_node"
	ImageNameLiRNode          = "lir_node"
	ImageNameChainMaker       = "chainmaker"
	ImageNameFabricOrder      = "fabric-orderer"
	ImageNameFabricPeer       = "fabric-peer"
	ImageNameFiscoBcos        = "fiscoorg/fiscobcos"
	AllImages                 = "all_images"
	OperationBuild            = "build"
	OperationRebuild          = "rebuild"
	OperationRemove           = "remove"
)

var (
	UserSelectedImage            = ImageNameEtcd
	UserSelectedOperation        = OperationBuild
	UserSelectedExperimentNumber = 1
	UserSelectedNumberOfHops     = 3
	UserSelectedLowRatio         = 50000
	UserSelectedHighRatio        = 250000

	// 业务镜像清单；构建依赖由 images/build.sh 统一处理。
	ImagesInBuildOrder = []string{
		ImageNameEtcd, ImageNameLiRNode, ImageNameChainMaker, ImageNameMaliciousNode,
		ImageNameRealTimePosition, ImageNameFabricPeer, ImageNameFabricOrder, ImageNameFiscoBcos,
	}
	ImageTags = map[string][]string{
		ImageNameEtcd:             {"quay.io/coreos/etcd:v3.5.21"},
		ImageNameLiRNode:          {"lir_node:latest"},
		ImageNameChainMaker:       {"chainmaker:latest"},
		ImageNameMaliciousNode:    {"malicious_node:latest"},
		ImageNameRealTimePosition: {"realtime_position:latest"},
		ImageNameFabricPeer:       {"hyperledger/fabric-peer:latest", "hyperledger/fabric-peer:3.0.0", "hyperledger/fabric-peer:3.0"},
		ImageNameFabricOrder:      {"hyperledger/fabric-orderer:latest", "hyperledger/fabric-orderer:3.0.0", "hyperledger/fabric-orderer:3.0"},
		ImageNameFiscoBcos:        {"fiscoorg/fiscobcos:v3.15.5"},
	}
	AvailableImages = func() map[string]interface{} {
		result := map[string]interface{}{AllImages: struct{}{}}
		for _, name := range ImagesInBuildOrder {
			result[name] = struct{}{}
		}
		return result
	}()
	AvailableOperations = map[string]interface{}{
		OperationBuild: struct{}{}, OperationRebuild: struct{}{}, OperationRemove: struct{}{},
	}
	ExistedImages = make(map[string]bool)
)
