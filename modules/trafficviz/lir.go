package trafficviz

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

type lirRouteStatus struct {
	Version int    `json:"version"`
	Stale   *int   `json:"stale"`
	Blocked []int  `json:"blocked"`
	Traffic string `json:"traffic"`
	Routes  []struct {
		Destination int `json:"destination"`
	} `json:"routes"`
}

func (s lirRouteStatus) ready(target int) bool {
	if s.Version <= 0 || s.Stale == nil || *s.Stale != 0 || slices.Contains(s.Blocked, target) {
		return false
	}
	for _, route := range s.Routes {
		if route.Destination == target {
			return true
		}
	}
	return false
}

// 初始路由就绪后交给动态控制器处理换星；不因运行中的短暂阻断终止 TCP。
func (m *Manager) waitDynamicLiR(ctx context.Context, source, target Node, reverse bool) error {
	if !source.DynamicLiR || !target.DynamicLiR || source.GraphID < 1 || source.GraphID > 255 || target.GraphID < 1 || target.GraphID > 255 {
		return fmt.Errorf("LiR 传输需要两个启用动态 LiR 的星座节点")
	}
	waitCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for {
		var a, b lirRouteStatus
		for _, item := range []struct {
			node   Node
			status *lirRouteStatus
		}{{source, &a}, {target, &b}} {
			if err := m.call(waitCtx, item.node, "/lirControl", map[string]any{"action": "inspect"}, item.status); err != nil {
				return fmt.Errorf("检查 LiR 路由失败: %w", err)
			}
			if !slices.Contains(strings.Fields(item.status.Traffic), "dynamic_lir_leases=1") {
				return fmt.Errorf("节点 %s 的内核模块不支持星座 LiR 任务映射，请更新并重新加载 pvm.ko 后重建星座", item.node.Name)
			}
		}
		if a.ready(target.GraphID) && (!reverse || b.ready(source.GraphID)) {
			return nil
		}
		if err := pause(waitCtx, 500*time.Millisecond); err != nil {
			return fmt.Errorf("LiR 路径尚未就绪，请检查星地/星间链路；TCP 还需要回程路径: %w", err)
		}
	}
}
