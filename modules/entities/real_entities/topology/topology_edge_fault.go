package topology

import (
	"context"
	"fmt"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/nodecontrol"
)

type EdgeFaultRequest struct {
	EdgeID     string `json:"edge_id"`
	ForwardPPM *int   `json:"forward_ppm,omitempty"`
	ReversePPM *int   `json:"reverse_ppm,omitempty"`
}

type EdgeFaultDirection struct {
	EdgeID  string                `json:"edge_id"`
	Source  string                `json:"source"`
	Target  string                `json:"target"`
	Fault   *nodeconfig.EdgeFault `json:"fault"`
	Applied bool                  `json:"applied"`
	Error   string                `json:"error,omitempty"`
}

type EdgeFaultSnapshot struct {
	EdgeID          string             `json:"edge_id"`
	ManualAvailable bool               `json:"manual_available"`
	Reason          string             `json:"reason,omitempty"`
	Forward         EdgeFaultDirection `json:"forward"`
	Reverse         EdgeFaultDirection `json:"reverse"`
}

func (t *Topology) edgeFaultCall(ctx context.Context, name, path string, data, result any) error {
	abstract := t.AbstractNodesMap[name]
	if abstract == nil {
		return fmt.Errorf("节点 %s 不属于当前拓扑", name)
	}
	n, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return err
	}
	if n.Pid <= 0 || n.Config == nil || (n.Config.Node["enable_sec_path_mab"] != "true" && n.Config.Node["mab_on_demand"] != "true") {
		return fmt.Errorf("%s 尚未运行或未启用 SEC_PATH_MAB", name)
	}
	return callEdgeFaultNode(ctx, n, path, data, result)
}

func callEdgeFaultNode(ctx context.Context, n *normal_node.NormalNode, path string, data, result any) error {
	port, err := nodeconfig.TrafficControlPort(n.Config)
	if err != nil {
		return err
	}
	return nodecontrol.Call(ctx, configs.TopConfiguration.BackendServiceConfig.LocalNetworkAddress,
		port, n.ContainerName, path, data, result)
}

// 控制权覆盖整张 MAB 图，避免只修改中间节点却遗漏源节点的自动实验。
func (t *Topology) manualEdgeFaultControl(ctx context.Context, claim bool) error {
	path := "/edgeFaultStatus"
	if claim {
		path = "/claimManualEdgeFault"
	}
	for _, abstract := range t.AllAbstractNodes {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		if n.Config == nil || (n.Config.Node["enable_sec_path_mab"] != "true" && n.Config.Node["mab_on_demand"] != "true") {
			continue
		}
		var status struct {
			ManualAvailable bool `json:"manual_available"`
		}
		if err := callEdgeFaultNode(ctx, n, path, struct{}{}, &status); err != nil {
			return err
		}
		if !status.ManualAvailable {
			return fmt.Errorf("%s 已由自动故障调度接管，不能手动修改链路故障", n.ContainerName)
		}
	}
	return nil
}

// HTTP 生命周期读锁保护拓扑身份；本锁串行化页面对同一拓扑的更新。
// 不改启动参数，运行值通过内核回读；持久化继续使用现有保存拓扑流程。
func (t *Topology) EdgeFault(ctx context.Context, request EdgeFaultRequest, update bool) (*EdgeFaultSnapshot, error) {
	t.edgeFaultMu.Lock()
	defer t.edgeFaultMu.Unlock()
	if request.EdgeID == "" {
		return nil, fmt.Errorf("缺少链路标识")
	}
	if update && request.ForwardPPM == nil && request.ReversePPM == nil {
		return nil, fmt.Errorf("请选择要修改的方向")
	}
	for _, rate := range []*int{request.ForwardPPM, request.ReversePPM} {
		if rate != nil && (*rate < 0 || *rate > 1000000) {
			return nil, fmt.Errorf("篡改概率必须为 0..1000000 的整数 ppm")
		}
	}
	snapshot := &EdgeFaultSnapshot{EdgeID: request.EdgeID}
	found := false
	for _, link := range t.Links {
		if link.SourceInterface == nil || link.TargetInterface == nil || link.SourceInterface.EdgeID != request.EdgeID {
			continue
		}
		snapshot.Forward = EdgeFaultDirection{EdgeID: link.SourceInterface.EdgeID, Source: link.SourceContainerName, Target: link.TargetContainerName}
		snapshot.Reverse = EdgeFaultDirection{EdgeID: link.TargetInterface.EdgeID, Source: link.TargetContainerName, Target: link.SourceContainerName}
		found = true
		break
	}
	if !found {
		return nil, fmt.Errorf("链路不属于当前运行拓扑，请刷新页面")
	}
	directions := []*EdgeFaultDirection{&snapshot.Forward, &snapshot.Reverse}
	for _, direction := range directions {
		var remote struct {
			Fault *nodeconfig.EdgeFault `json:"fault"`
		}
		err := t.edgeFaultCall(ctx, direction.Source, "/getEdgeFault", map[string]any{"edge_id": direction.EdgeID}, &remote)
		if err == nil && remote.Fault == nil {
			err = fmt.Errorf("节点未返回链路策略，请更新节点镜像")
		}
		if err == nil {
			err = remote.Fault.Validate()
		}
		if err != nil {
			direction.Error = err.Error()
		} else {
			direction.Fault = remote.Fault
		}
	}
	if err := t.manualEdgeFaultControl(ctx, false); err != nil {
		snapshot.Reason = err.Error()
	}
	snapshot.ManualAvailable = snapshot.Reason == "" && snapshot.Forward.Error == "" && snapshot.Reverse.Error == ""
	if !update || !snapshot.ManualAvailable {
		return snapshot, nil
	}
	// 先完成所有节点的控制权检查/接管，再写概率；接管失败不会误报成功。
	if err := t.manualEdgeFaultControl(ctx, true); err != nil {
		snapshot.ManualAvailable, snapshot.Reason = false, err.Error()
		return snapshot, nil
	}
	for i, rate := range []*int{request.ForwardPPM, request.ReversePPM} {
		if rate == nil {
			continue
		}
		direction := directions[i]
		var remote struct {
			Fault *nodeconfig.EdgeFault `json:"fault"`
		}
		err := t.edgeFaultCall(ctx, direction.Source, "/setEdgeFault",
			map[string]any{"edge_id": direction.EdgeID, "corrupt_ppm": *rate}, &remote)
		if err == nil && (remote.Fault == nil || remote.Fault.CorruptPPM != *rate) {
			err = fmt.Errorf("节点回读值与请求不一致")
		}
		if err == nil {
			err = remote.Fault.Validate()
		}
		if err != nil {
			// 超时可能发生在写入之后，不能将旧值冒充当前值。
			direction.Fault, direction.Error = nil, err.Error()
		} else {
			direction.Fault, direction.Applied = remote.Fault, true
			learningSources := []string{t.mabSource}
			t.trafficMu.Lock()
			manager := t.traffic
			t.trafficMu.Unlock()
			if manager != nil {
				if task := manager.Snapshot(); task != nil && task.Network == "SEC_PATH_MAB" &&
					(task.State == "preparing" || task.State == "running" || task.State == "draining") {
					learningSources = []string{task.Source}
				}
			}
			if t.TopologyStartParams.NetworkConfig.Protocols.UsesChainMakerMAB() {
				learningSources = nil
				for _, node := range t.ChainmakerNodes {
					learningSources = append(learningSources, node.ContainerName)
				}
			}
			for _, source := range learningSources {
				if source == "" {
					continue
				}
				var sync struct {
					Synchronized bool `json:"synchronized"`
				}
				err := t.edgeFaultCall(ctx, source, "/syncMabEdgeFault", map[string]any{"edge_id": direction.EdgeID, "fault": remote.Fault}, &sync)
				if err != nil || !sync.Synchronized {
					direction.Applied = false
					direction.Error += fmt.Sprintf("链路值已更新，但 %s 学习模型同步未确认，请重试：%v；", source, err)
				}
			}
		}
	}
	return snapshot, nil
}
