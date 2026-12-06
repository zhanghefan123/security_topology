package network

type Params struct {
	Protocols            *Protocols `json:"protocols" mapstructure:"protocols"`
	BaseV4NetworkAddress string     `json:"base_v4_network_address" mapstructure:"ipv4_address_pool_cidr"`
	BaseV6NetworkAddress string     `json:"base_v6_network_address" mapstructure:"ipv6_address_pool_cidr"`
	ValidationListenPort int        `json:"validation_listen_port" mapstructure:"path_validation_service_port"`
	EnableFrr            bool       `json:"enable_frr" mapstructure:"frr_enabled"`
	OspfVersion          string     `json:"ospf_version" mapstructure:"ospf_version"`
	EnableSRv6           bool       `json:"enable_srv6" mapstructure:"srv6_enabled"`
	SRv6RoutingMode      string     `json:"srv6_routing_mode" mapstructure:"srv6_routing_mode"`
}

const (
	SRv6Static     = "static"
	SRv6Controller = "controller"
)

func (p Params) UsesControllerSRv6() bool {
	return p.EnableSRv6 && p.SRv6RoutingMode == SRv6Controller
}
