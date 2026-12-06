package configs

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/spf13/viper"

	"zhanghefan123/security_topology/services/http_server/params/startup"
)

func TestPhase2LegacyEquivalence(t *testing.T) {
	root := os.Getenv("TOPOLOGY_PHASE2_FIXTURES")
	if root == "" {
		t.Skip("set TOPOLOGY_PHASE2_FIXTURES to compare pre-migration snapshots")
	}
	v := viper.New()
	v.SetConfigFile(filepath.Join("..", "resources", "configuration.yml"))
	if err := v.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	defaults, err := decodeDefaultStartTopologyParams(v)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "phase2-current", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 21 {
		t.Fatalf("expected 21 comparisons, got %d", len(files))
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			current, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			old, err := os.ReadFile(filepath.Join(root, "phase2-baseline", filepath.Base(file)))
			if err != nil {
				t.Fatal(err)
			}
			var legacy startup.StartTopologyParams
			if err := json.Unmarshal(old, &legacy); err != nil {
				t.Fatal(err)
			}
			request, err := startup.DecodeExperimentStartTopologyParams(bytes.NewReader(current))
			if err != nil {
				t.Fatal(err)
			}
			merged, err := startup.MergeExperimentStartTopologyParams(defaults, request)
			if err != nil {
				t.Fatal(err)
			}
			compareWithoutValues(t, legacy, *merged)
			if err := startup.ProcessStartTopologyParams(&legacy); err != nil {
				t.Fatal(err)
			}
			if err := startup.ProcessStartTopologyParams(merged); err != nil {
				t.Fatal(err)
			}
			compareWithoutValues(t, legacy, *merged)
		})
	}
	actual, err := filepath.Glob(filepath.Join(root, "phase2-actual", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(actual) != 7 {
		t.Fatalf("expected 7 real topology requests, got %d", len(actual))
	}
	for _, file := range actual {
		t.Run("actual-"+filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			request, err := startup.DecodeExperimentStartTopologyParams(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			merged, err := startup.MergeExperimentStartTopologyParams(defaults, request)
			if err != nil {
				t.Fatal(err)
			}
			if err := startup.ProcessStartTopologyParams(merged); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func compareWithoutValues(t *testing.T, left, right startup.StartTopologyParams) {
	t.Helper()
	if reflect.DeepEqual(left, right) {
		return
	}
	a, _ := json.Marshal(left)
	b, _ := json.Marshal(right)
	var am, bm map[string]interface{}
	json.Unmarshal(a, &am)
	json.Unmarshal(b, &bm)
	var diff func(map[string]interface{}, map[string]interface{}, string)
	diff = func(x, y map[string]interface{}, prefix string) {
		for key, value := range x {
			other := y[key]
			if reflect.DeepEqual(value, other) {
				continue
			}
			xo, xok := value.(map[string]interface{})
			yo, yok := other.(map[string]interface{})
			if xok && yok {
				diff(xo, yo, prefix+key+".")
			} else {
				t.Errorf("effective parameter differs: %s%s", prefix, key)
			}
		}
	}
	diff(am, bm, "")
}
