package trafficviz

import (
	"encoding/json"
	"testing"
)

func TestDynamicLiRRequiresCommittedUnblockedRoute(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		ready        bool
	}{
		{"ready", `{"version":1,"stale":0,"blocked":[],"routes":[{"destination":2}]}`, true},
		{"uncommitted", `{"version":0,"stale":0,"routes":[{"destination":2}]}`, false},
		{"missing status", `{"version":1,"routes":[{"destination":2}]}`, false},
		{"stale interface", `{"version":1,"stale":1,"routes":[{"destination":2}]}`, false},
		{"gated", `{"version":1,"stale":0,"blocked":[2],"routes":[{"destination":2}]}`, false},
		{"unrelated gate", `{"version":1,"stale":0,"blocked":[3],"routes":[{"destination":2}]}`, true},
		{"no path", `{"version":1,"stale":0,"routes":[{"destination":3}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var status lirRouteStatus
			if err := json.Unmarshal([]byte(tc.status), &status); err != nil {
				t.Fatal(err)
			}
			if status.ready(2) != tc.ready {
				t.Fatalf("unexpected readiness for %s", tc.status)
			}
		})
	}
}
