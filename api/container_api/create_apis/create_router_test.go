package create_apis

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	docker "github.com/docker/docker/client"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/services/http_server/params/startup"
	topologyparams "zhanghefan123/security_topology/services/http_server/params/topology"
)

func TestRouterContainerCapabilitiesAndLegacyIdentity(t *testing.T) {
	previous := configs.TopConfiguration
	t.Cleanup(func() { configs.TopConfiguration = previous })
	configs.TopConfiguration = &configs.TopConfig{StartTopologyParams: &startup.StartTopologyParams{}}
	configs.TopConfiguration.StartTopologyParams.ImagesConfig.LirNodeImageName = "unified-runtime:test"
	configs.TopConfiguration.PathConfig.ConfigGeneratePath = t.TempDir()
	configs.TopConfiguration.PathConfig.ResourcesPath = t.TempDir()
	mabDir := filepath.Join(configs.TopConfiguration.PathConfig.ResourcesPath, "online_topologies")
	if err := os.MkdirAll(mabDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mabDir, "sec_path_mab_topology.json"), []byte(`{"nodes":[],"edges":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind    string
		pv, mab bool
	}{
		{"Router", false, false}, {"Router", true, false}, {"Router", true, true}, {"LirNode", true, true},
	} {
		t.Run(tc.kind+strconv.FormatBool(tc.pv)+strconv.FormatBool(tc.mab), func(t *testing.T) {
			router := nodes.NewRouterWithOptions(topologyparams.NodeParam{Type: tc.kind, Index: 1, EnablePathValidation: &tc.pv, EnableSecPathMab: &tc.mab})
			router.Config.Node = map[string]string{"container_name": router.ContainerName, "graph_node_id": "1", "enable_path_validation": strconv.FormatBool(tc.pv), "enable_sec_path_mab": strconv.FormatBool(tc.mab)}
			if err := nodeconfig.ConfigureTrafficService(router.Config, 10000, 1); err != nil {
				t.Fatal(err)
			}
			var request struct {
				container.Config
				HostConfig container.HostConfig
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasSuffix(r.URL.Path, "/containers/create") || r.URL.Query().Get("name") != router.ContainerName {
					t.Errorf("unexpected create request: %s", r.URL)
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"Id":"test-container"}`))
			}))
			defer server.Close()
			client, err := docker.NewClientWithOpts(docker.WithHost(server.URL), docker.WithVersion("1.43"))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if err := CreateRouter(context.Background(), client, router); err != nil {
				t.Fatal(err)
			}
			if request.Image != "unified-runtime:test" || request.Env[0] != "NODE_ROLE=router" {
				t.Fatalf("wrong runtime: %+v", request.Config)
			}
			deviceMounted := false
			for _, bind := range request.HostConfig.Binds {
				if bind == "/dev:/dev" {
					deviceMounted = true
				}
			}
			if deviceMounted != tc.pv {
				t.Fatal("native device mount did not follow path-validation capability")
			}
			data, err := os.ReadFile(filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, router.ContainerName, nodeconfig.FileName))
			if err != nil {
				t.Fatal(err)
			}
			var written nodeconfig.Config
			if err := json.Unmarshal(data, &written); err != nil {
				t.Fatal(err)
			}
			if written.Node["container_name"] != router.ContainerName || written.Node["enable_path_validation"] != strconv.FormatBool(tc.pv) {
				t.Fatal("wrong configuration persisted")
			}
			if (string(written.Learning.Topology) != "null") != tc.mab {
				t.Fatalf("MAB topology was not loaded according to capability: %s", written.Learning.Topology)
			}
		})
	}
}
