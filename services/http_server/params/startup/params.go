package startup

import (
	"zhanghefan123/security_topology/modules/chain_prepares/chainmaker_runtime"
	"zhanghefan123/security_topology/services/http_server/params/apps"
	"zhanghefan123/security_topology/services/http_server/params/blockchain"
	"zhanghefan123/security_topology/services/http_server/params/constellation"
	"zhanghefan123/security_topology/services/http_server/params/images"
	"zhanghefan123/security_topology/services/http_server/params/network"
	"zhanghefan123/security_topology/services/http_server/params/path_validation"
	"zhanghefan123/security_topology/services/http_server/params/resources"
	"zhanghefan123/security_topology/services/http_server/params/services"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

type StartTopologyParams struct {
	// Execution-only state; never accept a run or identity set from a request/default config.
	ChainMakerRuntime    *chainmaker_runtime.Run              `json:"-" mapstructure:"-"`
	BlockChainParams     blockchain.BlockChainParams          `json:"block_chain_params" mapstructure:"blockchain"`
	PathValidationParams path_validation.PathValidationParams `json:"path_validation_params" mapstructure:"path_validation"`
	TopologyParams       topologyparams.TopologyParams        `json:"topology_params" mapstructure:"-"`
	NetworkConfig        network.Params                       `json:"network_config" mapstructure:"network"`
	ConstellationConfig  constellation.Params                 `json:"constellation_config" mapstructure:"constellation"`
	ImagesConfig         images.Params                        `json:"images_config" mapstructure:"container_images"`
	ServicesConfig       services.Params                      `json:"services_config" mapstructure:"services"`
	AppsConfig           apps.Params                          `json:"apps_config" mapstructure:"applications"`
	ResourcesConfig      resources.Params                     `json:"resources_config" mapstructure:"container_resources"`
}
