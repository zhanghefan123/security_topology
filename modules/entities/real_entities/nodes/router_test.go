package nodes

import (
	"testing"
	"zhanghefan123/security_topology/modules/entities/types"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

func TestRouterOptionsKeepLegacyIdentity(t *testing.T) {
	enabled := true
	for _, kind := range []string{"Router", "LirNode"} {
		options := topologyparams.NodeParam{Type: kind, Index: 3, X: 20, Y: 30, EnablePathValidation: &enabled}
		options.SpecialParams.MaliciousParams.CorruptRatio = topologyparams.RatioDistribution{Start: 50000, End: 250000}
		router := NewRouterWithOptions(options)
		if router.ContainerName != kind+"-3" || !router.Options.PathValidationEnabled() || router.Options.SpecialParams.MaliciousParams.CorruptRatio.End != 250000 {
			t.Fatalf("lost identity or capabilities: %+v", router)
		}
		prefix := "r"
		if kind == "LirNode" {
			prefix = "ln"
		}
		if types.GetPrefix(router.Type) != prefix || router.X != 20 || router.Y != 30 {
			t.Fatal("lost legacy interface identity or coordinates")
		}
	}
}
