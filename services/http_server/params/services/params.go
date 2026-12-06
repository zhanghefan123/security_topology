package services

import "zhanghefan123/security_topology/api/etcd_api"

type EtcdPrefix struct {
	SatellitesPrefix     string `json:"satellites_prefix" mapstructure:"satellites"`
	GroundStationsPrefix string `json:"ground_stations_prefix" mapstructure:"ground_stations"`
	ISLsPrefix           string `json:"isls_prefix" mapstructure:"inter_satellite_links"`
	GSLsPrefix           string `json:"gsls_prefix" mapstructure:"ground_satellite_links"`
}

type EtcdConfig struct {
	ClientPort int                   `json:"client_port" mapstructure:"client_port"`
	PeerPort   int                   `json:"peer_port" mapstructure:"peer_port"`
	DataDir    string                `json:"data_dir" mapstructure:"data_dir"`
	EtcdName   string                `json:"etcd_name" mapstructure:"container_name"`
	EtcdPrefix EtcdPrefix            `json:"etcd_prefix" mapstructure:"key_prefixes"`
	WriteBatch etcd_api.BatchOptions `json:"write_batch" mapstructure:"write_batch"`
}

type WebConfig struct {
	StartPort int `json:"start_port" mapstructure:"base_port"`
}

type PositionUpdateConfig struct {
	Enabled  bool `json:"enabled" mapstructure:"enabled"`
	Interval int  `json:"interval" mapstructure:"interval_seconds"`
}

type DelayUpdateConfig struct {
	Enabled bool `json:"enabled" mapstructure:"enabled"`
}

type Params struct {
	Cleanup              CleanupConfig        `json:"cleanup" mapstructure:"cleanup"`
	ContainerStart       ContainerStartConfig `json:"container_start" mapstructure:"container_start"`
	LinkSetup            LinkSetupConfig      `json:"link_setup" mapstructure:"link_setup"`
	EtcdConfig           EtcdConfig           `json:"etcd_config" mapstructure:"etcd"`
	WebConfig            WebConfig            `json:"web_config" mapstructure:"node_web_terminal"`
	PositionUpdateConfig PositionUpdateConfig `json:"position_update_config" mapstructure:"position_updates"`
	DelayUpdateConfig    DelayUpdateConfig    `json:"delay_update_config" mapstructure:"link_updates"`
}
