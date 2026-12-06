package constellation

import (
	"context"
	"fmt"
	"path/filepath"

	"zhanghefan123/security_topology/api/route"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/controller/srv6"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/services/http_server/params/network"
)

// PrepareSRv6Routing reserves a per-node locator independent of link addresses.
// Service /128s are reached through explicit adjacency SID lists. No locator
// advertisements or underlay route learning are required.
func (c *Constellation) PrepareSRv6Routing() error {
	for _, abstract := range c.routingNodes() {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		if n.Id <= 0 || n.Id > 65535 {
			return fmt.Errorf("SRv6 address allocation requires node ID in 1..65535: %s", n.ContainerName)
		}
		base := fmt.Sprintf("fd00:5e6:%x:%x:", int(n.Type), n.Id)
		n.Config.SRv6 = nodeconfig.SRv6{
			Mode: network.SRv6Controller, Locator: base + ":/64",
			NodeAddress: base + ":2", LocalSID: base + ":1",
			ServiceAddress: nodeconfig.SRv6Service(int(n.Type), n.Id),
			Routes:         []nodeconfig.SRv6Route{}, Destinations: map[string]nodeconfig.SRv6Destination{},
			PathLengths: map[string]int{},
		}
	}
	return nil
}

func (c *Constellation) WriteControllerSRv6Configuration() error {
	all := c.routingNodes()
	for _, abstract := range all {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		cfg := &n.Config.SRv6
		cfg.Routes = []nodeconfig.SRv6Route{}
		cfg.Destinations = map[string]nodeconfig.SRv6Destination{}
		cfg.PathLengths = map[string]int{}
		mapping := map[string][]string{}
		for _, other := range all {
			target, err := other.GetNormalNodeFromAbstractNode()
			if err != nil {
				return err
			}
			if target.ContainerName == n.ContainerName {
				continue
			}
			address := target.Config.SRv6.ServiceAddress
			cfg.Destinations[target.ContainerName] = nodeconfig.SRv6Destination{IPv6: address, Interface: "lo"}
			mapping[target.ContainerName] = []string{address, "lo"}
			// Dynamic paths and physical egress interfaces live in the controller,
			// not in this startup configuration file.
		}
		if err := nodeconfig.Write(filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, n.ContainerName), n.Config); err != nil {
			return err
		}
		// Normal satellites' IPv6 applications still consume these text mappings.
		if err := route.WriteIpv6DestinationMappingIntoFile(n.ContainerName, mapping); err != nil {
			return err
		}
	}
	return nil
}

func (c *Constellation) StartSRv6Routing() error {
	if _, started := c.systemStartSteps[StartSRv6Routing]; started {
		return nil
	}
	controller := &srv6.Controller{
		Snapshot: c.routingLinkSnapshot,
		LogError: func(err error) { constellationLogger.Errorf("SRv6: %v", err) },
		LogInfo:  func(message string) { constellationLogger.Infof("SRv6: %s", message) },
		ResolvePID: func(ctx context.Context, name string) (int, error) {
			info, err := c.client.ContainerInspect(ctx, name)
			if err != nil {
				return 0, err
			}
			if info.ContainerJSONBase == nil || info.State == nil || !info.State.Running || info.State.Pid <= 0 {
				return 0, fmt.Errorf("container %s is not running", name)
			}
			return info.State.Pid, nil
		},
	}
	for _, abstract := range c.routingNodes() {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		identity, err := routingNode(abstract)
		if err != nil {
			return err
		}
		if identity.InterfacePrefix == "" {
			return fmt.Errorf("%s: missing business interface prefix", identity.Name)
		}
		controller.Nodes = append(controller.Nodes, srv6.Node{Node: identity, Config: n.Config.SRv6})
	}
	if err := controller.Start(c.ServiceContext); err != nil {
		return err
	}
	c.runRoutingController(controller)
	c.systemStartSteps[StartSRv6Routing] = struct{}{}
	return nil
}
