package startup

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"zhanghefan123/security_topology/services/http_server/params/network"
)

const experimentGraph = `"topology_params":{"nodes":[{"type":"Router","index":1}],"links":[],"per_link_delay":2.5}`

func TestExperimentSRv6ModeInheritanceAndExplicitOverride(t *testing.T) {
	defaults := webDefaults()
	defaults.NetworkConfig.EnableSRv6 = true
	defaults.NetworkConfig.SRv6RoutingMode = network.SRv6Controller
	for _, explicit := range []string{"", network.SRv6Static, network.SRv6Controller} {
		t.Run("mode_"+explicit, func(t *testing.T) {
			override := `{}`
			want := network.SRv6Static
			if explicit != "" {
				override = `{"network_config":{"srv6_routing_mode":"` + explicit + `"}}`
				want = explicit
			}
			request, err := DecodeExperimentStartTopologyParams(strings.NewReader(`{` + experimentGraph + `,"overrides":` + override + `}`))
			if err != nil {
				t.Fatal(err)
			}
			merged, err := MergeExperimentStartTopologyParams(defaults, request)
			if err != nil {
				t.Fatal(err)
			}
			if merged.NetworkConfig.SRv6RoutingMode != want || !merged.NetworkConfig.EnableSRv6 ||
				defaults.NetworkConfig.SRv6RoutingMode != network.SRv6Controller {
				t.Fatalf("mode inheritance or explicit override lost: %+v", merged.NetworkConfig)
			}
		})
	}
}

func TestExperimentOverridesPreserveDefaultsAndSourceUnits(t *testing.T) {
	defaults := webDefaults()
	defaults.PathValidationParams.BasicConfig.HashSeed = 5
	defaults.PathValidationParams.SecPathMabConfig.ExperimentType = 0
	before, _ := json.Marshal(defaults)
	request, err := DecodeExperimentStartTopologyParams(strings.NewReader(`{` + experimentGraph + `,"overrides":{
		"resources_config":{"enabled":false,"cpu_limit":0},
		"block_chain_params":{"basic_block_chain_params":{"consensus_thread_count":0,"blockchain_type":"长安链","consensus_type":"TBFT"}},
		"path_validation_params":{"basic_config":{"transmission_type":2},"sec_path_mab_config":{"experiment_type":1},"multipath_config":{"multipath_file_name":"experiment.txt"}}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	requestBefore, _ := json.Marshal(request)
	for i := 0; i < 2; i++ {
		merged, err := MergeExperimentStartTopologyParams(defaults, request)
		if err != nil {
			t.Fatal(err)
		}
		if merged.ResourcesConfig.Enabled || merged.ResourcesConfig.CpuLimit != 0 || merged.BlockChainParams.BasicBlockChainParmas.ConsensusThreadCount != 0 {
			t.Fatal("false/zero override lost")
		}
		if merged.PathValidationParams.BasicConfig.HashSeed != 5 || merged.PathValidationParams.BasicConfig.TransmissionType != 2 || merged.PathValidationParams.SecPathMabConfig.ExperimentType != 1 || merged.PathValidationParams.MultipathConfig.MultipathFileName != "experiment.txt" || merged.TopologyParams.PerLinkDelay != 2.5 {
			t.Fatal("experiment settings or defaults lost")
		}
		if merged.ImagesConfig.ChainMakerNodeImageName != "chainmaker" || merged.ServicesConfig.EtcdConfig.ClientPort != 2379 {
			t.Fatal("inherited execution defaults lost")
		}
		if err := ProcessStartTopologyParams(merged); err != nil {
			t.Fatal(err)
		}
		if merged.ConstellationConfig.ISLBandwidth != 10_000_000 {
			t.Fatal("bandwidth processed more than once")
		}
		merged.TopologyParams.Nodes[0].Index = 99
	}
	after, _ := json.Marshal(defaults)
	requestAfter, _ := json.Marshal(request)
	if !reflect.DeepEqual(before, after) || !reflect.DeepEqual(requestBefore, requestAfter) {
		t.Fatal("shared input mutated")
	}
}

func TestExperimentRejectsInvalidOverrides(t *testing.T) {
	for name, override := range map[string]string{
		"unknown root":       `{"services_confgi":{}}`,
		"unknown nested":     `{"services_config":{"etcd_config":{"clinet_port":1234}}}`,
		"derived enum":       `{"block_chain_params":{"basic_block_chain_params":{"BlockchainType":1}}}`,
		"replace graph":      `{"topology_params":{"nodes":[]}}`,
		"null scalar":        `{"resources_config":{"cpu_limit":null}}`,
		"null section":       `{"services_config":null}`,
		"wrong scalar":       `{"resources_config":{"cpu_limit":"two"}}`,
		"fractional integer": `{"path_validation_params":{"basic_config":{"hash_seed":1.5}}}`,
		"wrong section":      `{"services_config":[]}`,
		"negative resources": `{"resources_config":{"cpu_limit":-1}}`,
	} {
		t.Run(name, func(t *testing.T) {
			request, err := DecodeExperimentStartTopologyParams(strings.NewReader(`{` + experimentGraph + `,"overrides":` + override + `}`))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := MergeExperimentStartTopologyParams(webDefaults(), request); err == nil {
				t.Fatal("invalid override accepted")
			}
		})
	}
	for _, body := range []string{`{}`, `null`, `{"topology_params":{"nodes":[]}}`, `{"topology_params":{"nodes":[{"type":"Router","index":1}],"per_link_delay":-1}}`} {
		request, err := DecodeExperimentStartTopologyParams(strings.NewReader(body))
		if err == nil {
			_, err = MergeExperimentStartTopologyParams(webDefaults(), request)
		}
		if err == nil {
			t.Fatalf("invalid graph accepted: %s", body)
		}
	}
}

func TestExperimentDecoderRejectsWrongProtocol(t *testing.T) {
	for _, body := range []string{`{"nodes":[]}`, `{` + experimentGraph + `,"toplogy_params":{}}`, `{` + experimentGraph + `} {}`, `{"topology_params":{"nodes":[{"index":1,"type":"Router","typo":3}]}}`} {
		if _, err := DecodeExperimentStartTopologyParams(strings.NewReader(body)); err == nil {
			t.Fatal("unknown fields or extra JSON accepted")
		}
	}
}
