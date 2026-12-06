package container_api

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	docker "github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"zhanghefan123/security_topology/modules/entities/real_entities/normal_node"
)

func containerProcessState(n *normal_node.NormalNode, info dockerTypes.ContainerJSON) string {
	if info.ContainerJSONBase == nil || info.State == nil {
		return fmt.Sprintf("%s container=%s cached_pid=%d: Docker state unavailable", n.ContainerName, n.ContainerId, n.Pid)
	}
	s := info.State
	return fmt.Sprintf("%s container=%s cached_pid=%d current_pid=%d status=%s running=%t restarting=%t restart_count=%d exit_code=%d OOMKilled=%t started_at=%s FinishedAt=%s error=%q",
		n.ContainerName, n.ContainerId, n.Pid, s.Pid, s.Status, s.Running, s.Restarting, info.RestartCount, s.ExitCode, s.OOMKilled, s.StartedAt, s.FinishedAt, s.Error)
}

func validateContainerProcess(n *normal_node.NormalNode, info dockerTypes.ContainerJSON) error {
	if info.ContainerJSONBase == nil || info.State == nil || !info.State.Running || info.State.Restarting || info.State.Pid <= 0 {
		return fmt.Errorf("container is not running: %s", containerProcessState(n, info))
	}
	if n.Pid > 0 && n.Pid != info.State.Pid {
		return fmt.Errorf("container PID changed; recreate topology instead of reusing its namespace: %s", containerProcessState(n, info))
	}
	return nil
}

// CheckContainerProcess 只校验原进程，不刷新缓存 PID 或尝试自动重启。
func CheckContainerProcess(parent context.Context, client *docker.Client, n *normal_node.NormalNode) error {
	if n.Pid <= 0 {
		return fmt.Errorf("%s container=%s: no valid startup PID was recorded", n.ContainerName, n.ContainerId)
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	info, err := client.ContainerInspect(ctx, n.ContainerId)
	if err != nil {
		return fmt.Errorf("inspect %s container=%s cached_pid=%d: %w", n.ContainerName, n.ContainerId, n.Pid, err)
	}
	return validateContainerProcess(n, info)
}

// 日志可能含超长行；流式读取只保留末尾，避免诊断耗尽内存。
type startupTail struct{ data []byte }

func (w *startupTail) Write(p []byte) (int, error) {
	const limit = 4096
	n := len(p)
	if n >= limit {
		w.data = append(w.data[:0], p[n-limit:]...)
	} else {
		if excess := len(w.data) + n - limit; excess > 0 {
			w.data = w.data[excess:]
		}
		w.data = append(w.data, p...)
	}
	return n, nil
}

// StartupDiagnostics 使用独立的诊断上下文，由调用方限制总预算并保留原始错误。
func StartupDiagnostics(parent context.Context, client *docker.Client, n *normal_node.NormalNode) string {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	info, err := client.ContainerInspect(ctx, n.ContainerId)
	if err != nil {
		return fmt.Sprintf("%s container=%s cached_pid=%d: diagnostic inspect failed: %v", n.ContainerName, n.ContainerId, n.Pid, err)
	}
	summary := containerProcessState(n, info)
	if info.Config == nil {
		return summary + "; container log configuration unavailable"
	}
	stream, err := client.ContainerLogs(ctx, n.ContainerId, dockerTypes.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Timestamps: true, Tail: "100",
	})
	if err != nil {
		return fmt.Sprintf("%s; logs unavailable: %v", summary, err)
	}
	defer stream.Close()
	tail := &startupTail{}
	if info.Config.Tty {
		_, err = io.Copy(tail, stream)
	} else {
		_, err = stdcopy.StdCopy(tail, tail, stream)
	}
	if err != nil {
		summary += fmt.Sprintf("; incomplete logs: %v", err)
	}
	return summary + "\nlast container logs:\n" + strings.TrimSpace(strings.ToValidUTF8(string(tail.data), "�"))
}
