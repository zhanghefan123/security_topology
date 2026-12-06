package normal_node

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// GenerateFrrConfig renders both address families into one integrated config.
func (n *NormalNode) GenerateFrrConfig(routerID int, version string) error {
	v4, v6 := version == "ospfv2" || version == "dual", version == "ospfv3" || version == "dual"
	if !v4 && !v6 {
		return fmt.Errorf("unsupported OSPF version: %s", version)
	}
	var config strings.Builder
	a, b, c, d := routerID>>24&255, routerID>>16&255, routerID>>8&255, routerID&255
	if v6 {
		if n.Id <= 0 || n.Id > 65535 {
			return fmt.Errorf("invalid IPv6 service node ID: %s", n.ContainerName)
		}
		address := nodeconfig.PlainIPv6Service(int(n.Type), n.Id)
		fmt.Fprintf(&config, FrrV6StartInfo, n.ContainerName, address, address, a, b, c, d)
	} else {
		fmt.Fprintf(&config, FrrV4StartInfo, n.ContainerName)
	}
	if v4 {
		if v6 {
			config.WriteString("router ospf\n")
		}
		fmt.Fprintf(&config, " ospf router-id %d.%d.%d.%d\nexit\n!\n", a, b, c, d)
	}
	names := make([]string, 0, len(n.IfNameToInterfaceMap))
	for name := range n.IfNameToInterfaceMap {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if v4 {
			fmt.Fprintf(&config, InterfaceV4Command+"\n!\n", name)
		}
		if v6 {
			fmt.Fprintf(&config, InterfaceV6Command, name)
		}
	}
	config.WriteString(FrrEndV6Info)
	directory := filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, n.ContainerName, "route")
	if err := os.MkdirAll(directory, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, "frr.conf"), []byte(config.String()), 0644)
}
