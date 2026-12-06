package create_apis

import (
	"context"
	"encoding/json"
	"fmt"
	docker "github.com/docker/docker/client"
	"os"
	"path/filepath"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
)

// CreateRouter 保留物理节点身份，运行统一 Python 镜像。
func CreateRouter(ctx context.Context, client *docker.Client, router *nodes.Router) error {
	if err := prepareRouterLearning(router); err != nil {
		return err
	}
	return createUnifiedNode(ctx, client, router.NormalNode, "router")
}

func prepareRouterLearning(router *nodes.Router) error {
	if router.Config == nil || router.Config.Node["container_name"] != router.ContainerName {
		return fmt.Errorf("node configuration identity mismatch for %s", router.ContainerName)
	}
	if router.Id == 1 && router.Config.Node["enable_sec_path_mab"] == "true" {
		if router.Config.Node["chainmaker_p2p"] == "SEC_PATH_MAB" {
			return nil
		}
		if len(router.Config.Learning.Topology) != 0 {
			return nil
		}
		topologyPath := filepath.Join(configs.TopConfiguration.PathConfig.ResourcesPath, "online_topologies", "sec_path_mab_topology.json")
		data, err := os.ReadFile(topologyPath)
		if err != nil {
			return fmt.Errorf("read MAB topology: %w", err)
		}
		if !json.Valid(data) {
			return fmt.Errorf("invalid MAB topology %s", topologyPath)
		}
		var schema map[string]json.RawMessage
		if err := json.Unmarshal(data, &schema); err != nil {
			return err
		}
		for _, key := range []string{"pv_links", "links", "access_links", "direct_links"} {
			if _, exists := schema[key]; exists {
				return fmt.Errorf("legacy MAB topology %s: regenerate with a single edges list", key)
			}
		}
		var edges []json.RawMessage
		if err := json.Unmarshal(schema["edges"], &edges); err != nil || edges == nil {
			return fmt.Errorf("MAB topology requires an edges array: regenerate %s", topologyPath)
		}
		router.Config.Learning.Topology = data
	}
	return nil
}
