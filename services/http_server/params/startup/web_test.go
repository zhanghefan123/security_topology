package startup

import (
	"encoding/json"
	"testing"

	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/services/http_server/params/network"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

func webDefaults() *StartTopologyParams {
	defaults := &StartTopologyParams{}
	defaults.ConstellationConfig.StartTime = "2024|4|9|14|43|0"
	defaults.ConstellationConfig.ISLBandwidth = 10
	defaults.NetworkConfig.OspfVersion = "ospfv2"
	defaults.NetworkConfig.BaseV4NetworkAddress = "192.168.0.0/16"
	defaults.BlockChainParams.BasicBlockChainParmas.ConsensusThreadCount = 20
	defaults.BlockChainParams.BasicBlockChainParmas.DdosWarningRate = 7
	defaults.ImagesConfig.ChainMakerNodeImageName = "chainmaker"
	defaults.ServicesConfig.EtcdConfig.ClientPort = 2379
	defaults.ResourcesConfig.CpuLimit = 2
	return defaults
}

func TestWebStartMergeAndRepeatedProcessing(t *testing.T) {
	defaults := webDefaults()
	defaults.NetworkConfig.EnableSRv6 = true
	defaults.NetworkConfig.SRv6RoutingMode = network.SRv6Controller
	before, _ := json.Marshal(defaults)
	var request WebStartTopologyParams
	err := json.Unmarshal([]byte(`{
		"network_env":"custom", "access_link_bandwidth":8,
		"blockchain_type":"长安链", "consensus_type":"TBFT",
		"consensus_thread_count":25,
		"consensus_node_cpu":0, "consensus_node_memory":1024,
		"nodes":[{"index":1,"type":"ChainMakerNode","x":100,"y":200},
		         {"index":1,"type":"Router","x":300,"y":200}],
		"links":[{"source_node":{"index":1,"type":"ChainMakerNode"},
		          "target_node":{"index":1,"type":"Router"},"link_type":"access"}]
	}`), &request)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		merged, err := MergeWebStartTopologyParams(defaults, &request)
		if err != nil {
			t.Fatal(err)
		}
		basic := merged.BlockChainParams.BasicBlockChainParmas
		if basic.BlockchainTypeStr != "长安链" || basic.ConsensusType != "TBFT" || basic.ConsensusThreadCount != 25 {
			t.Fatalf("Web overrides not preserved: %+v", basic)
		}
		if merged.ResourcesConfig.CpuLimit != 0 || merged.ResourcesConfig.MemoryLimit != 1024 {
			t.Fatalf("explicit zero or MB memory lost: %+v", merged.ResourcesConfig)
		}
		if merged.NetworkConfig.SRv6RoutingMode != network.SRv6Static || !merged.NetworkConfig.EnableSRv6 ||
			merged.NetworkConfig.EnableFrr != defaults.NetworkConfig.EnableFrr {
			t.Fatalf("regular Web topology must scope inherited SRv6 mode without changing protocol switches: %+v", merged.NetworkConfig)
		}
		if merged.ImagesConfig.ChainMakerNodeImageName != "chainmaker" || merged.ServicesConfig.EtcdConfig.ClientPort != 2379 || basic.DdosWarningRate != 7 {
			t.Fatal("server execution defaults were lost")
		}
		if merged.ConstellationConfig.ISLBandwidth != 10 || !merged.ConstellationConfig.GoStartTime.IsZero() {
			t.Fatal("defaults must remain unprocessed until execution")
		}
		if err := ProcessStartTopologyParams(merged); err != nil {
			t.Fatal(err)
		}
		if merged.ConstellationConfig.ISLBandwidth != 10_000_000 || merged.BlockChainParams.BasicBlockChainParmas.BlockchainType != types.ChainType_ChainMaker {
			t.Fatal("execution conversion must happen once per fresh request")
		}
		merged.TopologyParams.Nodes[0].X = 999
		merged.TopologyParams.Links[0].SourceNode.Index = 99
	}
	after, _ := json.Marshal(defaults)
	if string(before) != string(after) || request.Nodes[0].X != 100 || request.Links[0].SourceNode.Index != 1 {
		t.Fatal("merged execution mutated the defaults or caller request")
	}
}

func TestWebStartOmittedOverridesKeepDefaults(t *testing.T) {
	request := &WebStartTopologyParams{Nodes: []topologyparams.NodeParam{{Type: "Router", Index: 1}}}
	merged, err := MergeWebStartTopologyParams(webDefaults(), request)
	if err != nil {
		t.Fatal(err)
	}
	if merged.BlockChainParams.BasicBlockChainParmas.ConsensusThreadCount != 20 || merged.ResourcesConfig.CpuLimit != 2 {
		t.Fatal("omitted delta fields must preserve server defaults")
	}
	if merged.TopologyParams.Links == nil {
		t.Fatal("a topology without links must serialize as an empty array")
	}
}

func TestWebStartRejectsInvalidGraph(t *testing.T) {
	node := topologyparams.NodeParam{Type: "Router", Index: 1}
	cases := map[string]*WebStartTopologyParams{
		"nil":               nil,
		"empty":             {},
		"duplicate":         {Nodes: []topologyparams.NodeParam{node, node}},
		"invalid index":     {Nodes: []topologyparams.NodeParam{{Type: "Router", Index: 0}}},
		"invalid type":      {Nodes: []topologyparams.NodeParam{{Type: "unknown", Index: 1}}},
		"dangling link":     {Nodes: []topologyparams.NodeParam{node}, Links: []topologyparams.LinkParam{{SourceNode: node, TargetNode: topologyparams.NodeParam{Type: "Router", Index: 2}, LinkType: "access"}}},
		"invalid link type": {Nodes: []topologyparams.NodeParam{node}, Links: []topologyparams.LinkParam{{SourceNode: node, TargetNode: node, LinkType: "unknown"}}},
	}
	for name, request := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := MergeWebStartTopologyParams(webDefaults(), request); err == nil {
				t.Fatal("invalid Web topology was accepted")
			}
		})
	}
	if _, err := MergeWebStartTopologyParams(nil, &WebStartTopologyParams{Nodes: []topologyparams.NodeParam{node}}); err == nil {
		t.Fatal("missing execution defaults were accepted")
	}
}
