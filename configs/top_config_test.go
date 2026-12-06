package configs

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mitchellh/mapstructure"
	"github.com/spf13/viper"

	"zhanghefan123/security_topology/services/http_server/params/startup"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

func TestExecutionDefaultsUseConfigurationTagsAndSourceUnits(t *testing.T) {
	v := viper.New()
	v.SetConfigFile(filepath.Join("..", "resources", "configuration.yml"))
	if err := v.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	defaults, err := decodeDefaultStartTopologyParams(v)
	if err != nil {
		t.Fatal(err)
	}
	if defaults.NetworkConfig.OspfVersion != "ospfv2" || defaults.NetworkConfig.BaseV4NetworkAddress != "192.168.0.0/16" {
		t.Fatal("network defaults were not decoded")
	}
	if defaults.PathValidationParams.BasicConfig.BfEffectiveBits != 407 || defaults.PathValidationParams.BasicConfig.LiRSingleTimeEncodingCount != -1 {
		t.Fatal("path validation configuration names were not decoded")
	}
	if defaults.BlockChainParams.ChainMakerParams.ChainMakerBuild != "./build" || defaults.BlockChainParams.ChainMakerParams.RpcStartPort != 12301 || defaults.BlockChainParams.FabricParams.PeerListenStartPort != 5050 {
		t.Fatal("nested blockchain configuration names were not decoded")
	}
	if defaults.ConstellationConfig.ISLBandwidth != 10 || !defaults.ConstellationConfig.GoStartTime.IsZero() {
		t.Fatal("defaults were prematurely processed")
	}
	// Catch ignored/misspelled YAML keys inside execution sections.
	var shape map[string]interface{}
	if err := mapstructure.Decode(defaults, &shape); err != nil {
		t.Fatal(err)
	}
	var checkKeys func(map[string]interface{}, map[string]interface{}, string)
	checkKeys = func(config, known map[string]interface{}, prefix string) {
		// Viper normalizes YAML keys to lowercase; mapstructure tags preserve
		// canonical chain parameter names such as TBFT_propose_timeout.
		caseInsensitive := make(map[string]interface{}, len(known))
		for key, value := range known {
			caseInsensitive[strings.ToLower(key)] = value
		}
		for key, value := range config {
			decoded, exists := caseInsensitive[strings.ToLower(key)]
			if !exists {
				t.Errorf("unknown execution config key: %s%s", prefix, key)
				continue
			}
			if nested, ok := value.(map[string]interface{}); ok {
				if nestedShape, ok := decoded.(map[string]interface{}); ok {
					checkKeys(nested, nestedShape, prefix+key+".")
				}
			}
		}
	}
	for key, value := range v.AllSettings() {
		if key == "paths" || key == "backend" {
			continue
		}
		known, exists := shape[key]
		if !exists {
			t.Errorf("unknown default section: %s", key)
			continue
		}
		checkKeys(value.(map[string]interface{}), known.(map[string]interface{}), key+".")
	}
	// Exercise the loaded YAML through the same merge + processing path as Web.
	for i := 0; i < 2; i++ {
		merged, err := startup.MergeWebStartTopologyParams(defaults, &startup.WebStartTopologyParams{Nodes: []topologyparams.NodeParam{{Type: "Router", Index: 1}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := startup.ProcessStartTopologyParams(merged); err != nil {
			t.Fatal(err)
		}
		if merged.ConstellationConfig.ISLBandwidth != 10_000_000 {
			t.Fatal("bandwidth conversion must occur once")
		}
	}
	if defaults.ConstellationConfig.ISLBandwidth != 10 {
		t.Fatal("shared default bandwidth mutated")
	}
}

func TestMissingConfigFailsBeforeReplacingGlobalState(t *testing.T) {
	oldPath, oldConfig := ConfigurationFilePath, TopConfiguration
	t.Cleanup(func() { ConfigurationFilePath, TopConfiguration = oldPath, oldConfig })
	ConfigurationFilePath = filepath.Join(t.TempDir(), "missing.yml")
	if err := InitLocalConfig(); err == nil {
		t.Fatal("missing config must be an error")
	}
	if TopConfiguration != oldConfig {
		t.Fatal("failed config read replaced the active configuration")
	}
}
