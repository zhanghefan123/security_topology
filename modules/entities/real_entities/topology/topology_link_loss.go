package topology

import (
	"context"
	"fmt"

	"zhanghefan123/security_topology/api/linux_tc_api"
)

// LinkLossDirection 表示一个方向的实际 netem 丢包配置；读取失败时不返回旧值。
type LinkLossDirection struct {
	Source  string         `json:"source"`
	Target  string         `json:"target"`
	Fault   *LinkLossValue `json:"fault"`
	Applied bool           `json:"applied"`
	Error   string         `json:"error,omitempty"`
}

type LinkLossValue struct {
	LossPPM int `json:"loss_ppm"`
}
type LinkLossSnapshot struct {
	EdgeID          string            `json:"edge_id"`
	ManualAvailable bool              `json:"manual_available"`
	Forward         LinkLossDirection `json:"forward"`
	Reverse         LinkLossDirection `json:"reverse"`
}

// LinkLoss 按当前拓扑解析接口，不接受客户端提供的 PID 或接口名。
// 与 MAB 故障设置共用更新锁，但不要求启用 MAB，也不修改其故障状态。
func (t *Topology) LinkLoss(ctx context.Context, request EdgeFaultRequest, update bool) (*LinkLossSnapshot, error) {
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
			return nil, fmt.Errorf("通用丢包率必须为 0..1000000 ppm")
		}
	}
	for _, link := range t.Links {
		if link.SourceInterface == nil || link.TargetInterface == nil || link.SourceInterface.EdgeID != request.EdgeID {
			continue
		}
		s := &LinkLossSnapshot{EdgeID: request.EdgeID,
			Forward: LinkLossDirection{Source: link.SourceContainerName, Target: link.TargetContainerName},
			Reverse: LinkLossDirection{Source: link.TargetContainerName, Target: link.SourceContainerName}}
		for i, direction := range []*LinkLossDirection{&s.Forward, &s.Reverse} {
			name := link.SourceInterface.IfName
			if i == 1 {
				name = link.TargetInterface.IfName
			}
			var rate *int
			if update {
				rate = []*int{request.ForwardPPM, request.ReversePPM}[i]
			}
			apply := func() (int, error) {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
				abstract := t.AbstractNodesMap[direction.Source]
				if abstract == nil {
					return 0, fmt.Errorf("节点不属于当前拓扑")
				}
				node, err := abstract.GetNormalNodeFromAbstractNode()
				if err != nil {
					return 0, err
				}
				return linux_tc_api.InterfaceLoss(node.Pid, name, rate)
			}
			value, err := apply()
			if err != nil {
				direction.Error = err.Error()
			} else {
				direction.Fault = &LinkLossValue{LossPPM: value}
				direction.Applied = rate != nil
			}
		}
		s.ManualAvailable = s.Forward.Error == "" && s.Reverse.Error == ""
		return s, nil
	}
	return nil, fmt.Errorf("链路不属于当前运行拓扑，请刷新页面")
}
