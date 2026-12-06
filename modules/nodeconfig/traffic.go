package nodeconfig

import (
	"fmt"
	"strconv"
)

// ConfigureTrafficService declares a control capability, independent of node role.
func ConfigureTrafficService(cfg *Config, base, offset int) error {
	if base < 1 || offset < 1 || base > 65535-offset {
		return fmt.Errorf("invalid traffic control port: base %d + offset %d", base, offset)
	}
	cfg.Node["traffic_service_enabled"] = "true"
	cfg.Node["listen_port"] = strconv.Itoa(base + offset)
	return nil
}

func TrafficControlPort(cfg *Config) (int, error) {
	if cfg == nil || cfg.Node["traffic_service_enabled"] != "true" {
		return 0, nil
	}
	port, err := strconv.Atoi(cfg.Node["listen_port"])
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid traffic control port for %s", cfg.Node["container_name"])
	}
	return port, nil
}
