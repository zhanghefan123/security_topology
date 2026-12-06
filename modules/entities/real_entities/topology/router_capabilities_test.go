package topology

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"zhanghefan123/security_topology/api/route"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/services/http_server/params/startup"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

func TestRouterTopologyLegacyIdentityAndMultipathRefresh(t *testing.T) {
	previousConfig, previousInstance := configs.TopConfiguration, Instance
	t.Cleanup(func() { configs.TopConfiguration, Instance = previousConfig, previousInstance })
	for _, kind := range []string{"Router", "LirNode"} {
		t.Run(kind, func(t *testing.T) {
			enabled := true
			start := &startup.StartTopologyParams{}
			start.NetworkConfig.BaseV4NetworkAddress = "10.0.0.0/29"
			start.NetworkConfig.BaseV6NetworkAddress = "fd00::/124"
			start.NetworkConfig.ValidationListenPort = 10000
			for id := 1; id <= 3; id++ {
				start.TopologyParams.Nodes = append(start.TopologyParams.Nodes, topologyparams.NodeParam{Type: kind, Index: id, EnablePathValidation: &enabled})
			}
			for i := 0; i < 2; i++ {
				start.TopologyParams.Links = append(start.TopologyParams.Links, topologyparams.LinkParam{SourceNode: start.TopologyParams.Nodes[i], TargetNode: start.TopologyParams.Nodes[i+1], LinkType: "backbone"})
			}
			configs.TopConfiguration = &configs.TopConfig{StartTopologyParams: start}
			configs.TopConfiguration.PathConfig.ConfigGeneratePath = t.TempDir()
			configs.TopConfiguration.PathConfig.ResourcesPath = t.TempDir()
			instance := NewTopology(nil, nil, start)
			Instance = instance
			for _, generate := range []func() error{instance.GenerateNodes, instance.GenerateSubnets, instance.GenerateLinks} {
				if err := generate(); err != nil {
					t.Fatal(err)
				}
			}
			if len(instance.Routers) != 3 {
				t.Fatal("legacy nodes were not unified as routers")
			}
			for _, abstract := range instance.AllAbstractNodes {
				if _, ok := abstract.ActualNode.(*nodes.Router); !ok || abstract.Type != types.NetworkNodeType_Router {
					t.Fatal("separate legacy runtime remains")
				}
			}
			prefix := "r1_idx1"
			if kind == "LirNode" {
				prefix = "ln1_idx1"
			}
			if instance.Links[0].SourceInterface.IfName != prefix {
				t.Fatal("legacy interface name changed")
			}
			if err := route.PopulateNodeBasics(instance.AllAbstractNodes, instance.AllLinksMap); err != nil {
				t.Fatal(err)
			}
			pathDir := filepath.Join(configs.TopConfiguration.PathConfig.ResourcesPath, "multipath", "complex")
			if err := os.MkdirAll(pathDir, 0755); err != nil {
				t.Fatal(err)
			}
			// Intentionally retain legacy path names for a new Router topology.
			if err := os.WriteFile(filepath.Join(pathDir, "test.txt"), []byte("LirNode-1->LirNode-2->LirNode-3"), 0644); err != nil {
				t.Fatal(err)
			}
			for _, mode := range []types.MultipathRoutingType{types.MultipathRoutingType_MultipathSelir, types.MultipathRoutingType_Atlas} {
				if err := instance.RemoveAndRegenerateMultipath(int(mode), "test.txt"); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, kind+"-1", nodeconfig.FileName))
				if err != nil {
					t.Fatal(err)
				}
				var written nodeconfig.Config
				if err := json.Unmarshal(data, &written); err != nil {
					t.Fatal(err)
				}
				if len(written.Multipath["output_links"]) == 0 {
					t.Fatal("multipath configuration was not written for Router")
				}
			}
		})
	}
}
