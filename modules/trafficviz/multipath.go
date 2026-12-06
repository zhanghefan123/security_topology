package trafficviz

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"
	"zhanghefan123/security_topology/modules/multipath"
)

// installMultipath 全网 stage/pause/apply/commit 屏障；返回前不允许启动发送端。
// 即便请求超时也记录节点，回退使用独立上下文并保存可重试的清理函数。
func (m *Manager) installMultipath(ctx context.Context, j *job, p *multipath.Plan) error {
	names := []string{}
	peers := map[string]Node{}
	for _, n := range m.nodes {
		peers[n.Name] = n
	}
	for name := range p.Nodes {
		if peers[name].Port <= 0 {
			return fmt.Errorf("%s has no multipath control endpoint", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	attempted := []string{}
	rollback := func() error {
		var result error
		for _, name := range attempted {
			cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := m.call(cleanup, peers[name], "/multipathTask", map[string]any{"id": j.snapshot().ID, "action": "abort"}, nil)
			cancel()
			if err != nil {
				result = errors.Join(result, fmt.Errorf("restore %s: %w", name, err))
			}
		}
		return result
	}
	fail := func(err error) error {
		if restore := rollback(); restore != nil {
			m.mu.Lock()
			m.pendingCleanup = rollback
			m.mu.Unlock()
			return errors.Join(err, fmt.Errorf("多路径配置回退未完成，已阻止后续任务: %w", restore))
		}
		return err
	}
	var dimensions string
	for _, action := range []string{"stage", "pause", "apply", "commit"} {
		for _, name := range names {
			request := map[string]any{"id": j.snapshot().ID, "action": action}
			if action == "stage" {
				attempted = append(attempted, name)
				request["tables"] = p.Nodes[name]
				request["participants"] = names
				request["source"] = p.Source
				request["target"] = p.Target
				request["protocol"] = p.Protocol
				request["header_bytes"] = p.HeaderBytes
			}
			var reply struct {
				ID         string `json:"id"`
				Phase      string `json:"phase"`
				Dimensions string `json:"dimensions"`
			}
			if err := m.call(ctx, peers[name], "/multipathTask", request, &reply); err != nil {
				return fail(fmt.Errorf("%s multipath %s: %w", name, action, err))
			}
			expected := map[string]string{"stage": "staged", "pause": "paused", "apply": "applied", "commit": "committed"}[action]
			if reply.ID != j.snapshot().ID || reply.Phase != expected {
				return fail(fmt.Errorf("%s returned unexpected multipath transaction state", name))
			}
			if action == "stage" {
				if reply.Dimensions == "" {
					return fail(fmt.Errorf("%s missing multipath validation dimensions", name))
				}
				if dimensions != "" && dimensions != reply.Dimensions {
					return fail(fmt.Errorf("节点间 BF/验证参数不一致，拒绝启动多路径任务"))
				}
				dimensions = reply.Dimensions
			}
		}
	}
	return nil
}
