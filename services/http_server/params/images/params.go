package images

type Params struct {
	ConsensusSatelliteImageName string `json:"consensus_satellite_image_name" mapstructure:"consensus_satellite"`
	EtcdServiceImageName        string `json:"etcd_service_image_name" mapstructure:"etcd_service"`
	PositionServiceImageName    string `json:"position_service_image_name" mapstructure:"position_service"`
	ChainMakerNodeImageName     string `json:"chain_maker_node_image_name" mapstructure:"chainmaker_node"`
	MaliciousNodeImageName      string `json:"malicious_node_image_name" mapstructure:"malicious_node"`
	LirNodeImageName            string `json:"lir_node_image_name" mapstructure:"lir_node"`
	FabricPeerImageName         string `json:"fabric_peer_image_name" mapstructure:"fabric_peer"`
	FabricOrderImageName        string `json:"fabric_order_image_name" mapstructure:"fabric_orderer"`
	FiscoBcosImageName          string `json:"fisco_bcos_image_name" mapstructure:"fisco_bcos"`

	// Deprecated compatibility inputs. Runtime image selection uses LirNodeImageName only.
	NormalSatelliteImageName string `json:"normal_satellite_image_name" mapstructure:"normal_satellite"`
	GroundStationImageName   string `json:"ground_station_image_name" mapstructure:"ground_station"`
	RouterImageName          string `json:"router_image_name" mapstructure:"router"`
	LiRSatelliteImageName    string `json:"lir_satellite_image_name" mapstructure:"lir_satellite"`
}
