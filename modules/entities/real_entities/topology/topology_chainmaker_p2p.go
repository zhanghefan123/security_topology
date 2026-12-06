package topology

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/nodecontrol"
)

const WaitChainMakerP2P = "WaitChainMakerP2P"

func (t *Topology) chainMakerUsesNativeP2P() bool {
	selection := t.TopologyStartParams.NetworkConfig.Protocols
	return selection.UsesNativeChainMakerP2P()
}

// 在创建容器前检查双向路径及发布端口，不等业务进程启动后才发现配置错误。
func (t *Topology) validateChainMakerP2P() error {
	if !t.chainMakerUsesNativeP2P() {
		return nil
	}
	ports := map[int]string{}
	for _, abstract := range t.AllAbstractNodes {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		port, err := nodeconfig.TrafficControlPort(n.Config)
		if err != nil || port == 0 {
			return fmt.Errorf("%s 缺少统一网络控制端口", n.ContainerName)
		}
		ports[port] = n.ContainerName + " network control"
		id, err := strconv.Atoi(n.Config.Node["graph_node_id"])
		if err != nil || id < 1 || id > 255 {
			return fmt.Errorf("ChainMaker 协议承载的图节点 ID 必须在 1..255")
		}
	}
	params := t.TopologyStartParams
	for _, n := range t.ChainmakerNodes {
		id, _ := strconv.Atoi(n.Config.Node["graph_node_id"])
		for label, port := range map[string]int{
			"RPC": params.BlockChainParams.ChainMakerParams.RpcStartPort + n.Id - 1,
			"Web": params.ServicesConfig.WebConfig.StartPort + id,
		} {
			if previous := ports[port]; previous != "" {
				return fmt.Errorf("%s %s 端口 %d 与 %s 冲突", n.ContainerName, label, port, previous)
			}
			ports[port] = n.ContainerName + " " + label
		}
		routes := map[int]bool{}
		for _, route := range n.Config.Routing["unicast"] {
			if route.Source == id && len(route.NodeIDs) > 0 && len(route.NodeIDs) <= 64 {
				routes[route.Destination] = true
			}
		}
		for _, peer := range n.Config.Endpoints {
			if peer.ChainMakerP2PPort > 0 && peer.Name != n.ContainerName && !routes[peer.GraphNodeID] {
				return fmt.Errorf("ChainMaker 协议承载缺少 %s → %s 的有效路径（最多 64 跳）", n.ContainerName, peer.Name)
			}
		}
	}
	return nil
}

// 就绪表示接管规则已安装且 ChainMaker 进程已启动，不代表共识已经出块。
func (t *Topology) waitChainMakerP2P() error {
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Second)
	defer cancel()
	for _, n := range t.ChainmakerNodes {
		port, err := nodeconfig.TrafficControlPort(n.Config)
		if err != nil {
			return err
		}
		for {
			var result struct {
				Ready    bool   `json:"ready"`
				Error    string `json:"error"`
				Carrier  string `json:"carrier"`
				Learning struct {
					CandidateModel string `json:"candidate_model"`
				} `json:"learning"`
			}
			err = nodecontrol.Call(ctx, configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress,
				port, n.ContainerName, "/chainmakerP2PStatus", map[string]any{}, &result)
			if err == nil && result.Ready {
				if t.TopologyStartParams.NetworkConfig.Protocols.UsesChainMakerMAB() && result.Learning.CandidateModel != "simple_paths_v1" {
					return fmt.Errorf("%s 镜像不支持全部简单路径 MAB，请更新 lir_node 和 ChainMaker 镜像并重新创建拓扑", n.ContainerName)
				}
				if result.Carrier != t.TopologyStartParams.NetworkConfig.Protocols.ChainMakerP2P {
					return fmt.Errorf("%s P2P 承载协议不一致：期望 %s，节点报告 %s", n.ContainerName,
						t.TopologyStartParams.NetworkConfig.Protocols.ChainMakerP2P, result.Carrier)
				}
				break
			}
			if err == nil && result.Error != "" {
				return t.chainMakerStartupFailure(n, fmt.Errorf("%s P2P 承载初始化失败: %s", n.ContainerName, result.Error))
			}
			inspectCtx, inspectCancel := context.WithTimeout(ctx, 3*time.Second)
			state, inspectErr := t.client.ContainerInspect(inspectCtx, n.ContainerId)
			inspectCancel()
			if inspectErr == nil && state.State != nil && !state.State.Running {
				return t.chainMakerStartupFailure(n, fmt.Errorf("%s P2P 承载启动进程已退出（状态 %d）", n.ContainerName, state.State.ExitCode))
			}
			select {
			case <-ctx.Done():
				return t.chainMakerStartupFailure(n, fmt.Errorf("%s P2P 承载就绪超时: %v; %w", n.ContainerName, err, ctx.Err()))
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	t.topologyStartSteps[WaitChainMakerP2P] = struct{}{}
	return nil
}
