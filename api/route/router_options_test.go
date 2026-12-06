package route

import (
	"testing"

	"gonum.org/v1/gonum/graph/simple"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/intf"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/services/http_server/params/startup"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

func TestPopulateRouterCapabilitiesAndLegacyPorts(t *testing.T) {
	previous := configs.TopConfiguration
	t.Cleanup(func() { configs.TopConfiguration = previous })
	configs.TopConfiguration = &configs.TopConfig{StartTopologyParams: &startup.StartTopologyParams{}}
	config := configs.TopConfiguration.StartTopologyParams
	config.NetworkConfig.ValidationListenPort = 10000
	config.PathValidationParams.SecPathMabConfig.Enabled = true
	enabled, disabled := true, false
	graph := simple.NewDirectedGraph()
	all := []*node.AbstractNode{}
	for _, options := range []topologyparams.NodeParam{
		{Type: "Router", Index: 1},
		{Type: "LirNode", Index: 1},
		{Type: "Router", Index: 2, EnablePathValidation: &enabled, EnableSecPathMab: &disabled},
		{Type: "Router", Index: 3, EnablePathValidation: &enabled, EnableSecPathMab: &enabled},
	} {
		router := nodes.NewRouterWithOptions(options)
		router.Interfaces = []*intf.NetworkInterface{{SourceIpv4Addr: "10.0.0.1/24", SourceIpv6Addr: "fd00::1/64"}}
		all = append(all, node.NewAbstractNode(types.NetworkNodeType_Router, router, graph))
	}
	if err := PopulateNodeBasics(all, nil); err != nil {
		t.Fatal(err)
	}
	wantPV, wantMab := []string{"false", "true", "true", "true"}, []string{"false", "true", "false", "true"}
	ports := map[string]bool{}
	for i, abstract := range all {
		router := abstract.ActualNode.(*nodes.Router)
		cfg := router.Config.Node
		if cfg["enable_path_validation"] != wantPV[i] || cfg["enable_sec_path_mab"] != wantMab[i] || cfg["corrupt_ratio_end"] != "" || cfg["router_type"] != "" {
			t.Fatalf("wrong capabilities: %+v", cfg)
		}
		if ports[cfg["listen_port"]] {
			t.Fatal("control ports collide for Router and legacy LiR")
		}
		ports[cfg["listen_port"]] = true
		if router.ContainerName == "LirNode-1" && (cfg["listen_port"] != "10001" || cfg["business_interface_prefix"] != "ln1_idx") {
			t.Fatalf("legacy identity changed: %+v", cfg)
		}
	}
}
