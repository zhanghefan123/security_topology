package topology

import (
	"encoding/json"
	"testing"
)

func TestRouterCapabilitiesAndLegacyDefaults(t *testing.T) {
	for _, tc := range []struct {
		input   string
		pv, mab bool
	}{
		{`{"type":"Router"}`, false, false},
		{`{"type":"Router","enable_path_validation":true}`, true, true},
		{`{"type":"Router","enable_path_validation":true,"enable_sec_path_mab":false}`, true, false},
		{`{"type":"LirNode"}`, true, true},
		{`{"type":"LirNode","enable_path_validation":false}`, false, false},
	} {
		var n NodeParam
		if err := json.Unmarshal([]byte(tc.input), &n); err != nil {
			t.Fatal(err)
		}
		if err := n.ValidateRouterOptions(); err != nil {
			t.Fatal(err)
		}
		if n.PathValidationEnabled() != tc.pv || n.SecPathMabEnabled(true) != tc.mab {
			t.Fatalf("unexpected capabilities for %s", tc.input)
		}
		encoded, err := json.Marshal(n)
		if err != nil {
			t.Fatal(err)
		}
		var restored NodeParam
		if err := json.Unmarshal(encoded, &restored); err != nil {
			t.Fatal(err)
		}
		if restored.PathValidationEnabled() != tc.pv || restored.SecPathMabEnabled(true) != tc.mab {
			t.Fatalf("roundtrip lost explicit override: %s", encoded)
		}
	}
}

func TestInvalidRouterCapabilities(t *testing.T) {
	for _, input := range []string{
		`{"type":"Router","enable_sec_path_mab":true}`,
		`{"type":"ChainMakerNode","enable_path_validation":true}`,
		`{"type":"Router","enable_path_validation":true,"special_params":{"inner_router_type":1}}`,
		`{"type":"Router","enable_path_validation":true,"special_params":{"inner_router_type":9}}`,
		`{"type":"Router","enable_path_validation":true,"special_params":{"malicious_params":{"corrupt_ratio":{"start":3,"end":1}}}}`,
	} {
		var n NodeParam
		if err := json.Unmarshal([]byte(input), &n); err != nil {
			t.Fatal(err)
		}
		if n.ValidateRouterOptions() == nil {
			t.Fatalf("accepted invalid options: %s", input)
		}
	}
}
