package backend_service

type BackendServiceConfig struct {
	HttpListenPort      string `mapstructure:"http_listen_port"`
	LocalNetworkAddress string `mapstructure:"advertised_host_address"`
}
