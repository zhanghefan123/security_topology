package topology

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/pkg/stdcopy"

	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
)

const chainMakerStartupLogLimit = 64 * 1024

// startupLogTail retains the end of a stream, where Python normally prints its exception.
// Docker's line limit alone does not bound memory when a log contains very long lines.
type startupLogTail struct {
	data []byte
}

func (w *startupLogTail) Write(p []byte) (int, error) {
	n := len(p)
	if n >= chainMakerStartupLogLimit {
		w.data = append(w.data[:0], p[n-chainMakerStartupLogLimit:]...)
	} else {
		if excess := len(w.data) + n - chainMakerStartupLogLimit; excess > 0 {
			w.data = w.data[excess:]
		}
		w.data = append(w.data, p...)
	}
	return n, nil
}

// chainMakerStartupFailure captures diagnostics while the failed container is retained.
// Diagnostics have a separate deadline so an expired readiness context cannot skip them.
// Collection/persistence failures supplement the original error without deleting evidence.
func (t *Topology) chainMakerStartupFailure(n *nodes.ChainmakerNode, cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	state, err := t.client.ContainerInspect(ctx, n.ContainerId)
	if err != nil {
		return fmt.Errorf("%w；无法读取容器日志配置: %v", cause, err)
	}
	if state.Config == nil {
		return fmt.Errorf("%w；容器日志配置为空", cause)
	}
	stream, err := t.client.ContainerLogs(ctx, n.ContainerId, types.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Timestamps: true, Tail: "200",
	})
	if err != nil {
		return fmt.Errorf("%w；无法读取启动日志: %v", cause, err)
	}
	defer stream.Close()
	tail := &startupLogTail{}
	if state.Config.Tty {
		_, err = io.Copy(tail, stream)
	} else {
		_, err = stdcopy.StdCopy(tail, tail, stream)
	}
	content := string(tail.data)
	if strings.TrimSpace(content) == "" {
		if err != nil {
			return fmt.Errorf("%w；启动日志读取失败: %v", cause, err)
		}
		return fmt.Errorf("%w；容器没有可读取的控制台日志", cause)
	}
	details := ""
	if err != nil {
		details = fmt.Sprintf("；日志读取不完整: %v", err)
	}
	run := t.TopologyStartParams.ChainMakerRuntime
	paths, saveErr := run.Node(n.Id)
	logPath := filepath.Join(paths.Log, "startup-console.log")
	if saveErr == nil {
		saveErr = os.MkdirAll(paths.Log, 0700)
	}
	if saveErr == nil {
		saveErr = os.WriteFile(logPath, []byte(content), 0600)
	}
	if saveErr != nil {
		details += fmt.Sprintf("；启动日志保存失败: %v", saveErr)
	} else {
		details += "; 启动日志已保存: " + logPath
	}
	// Keep the HTTP error and backend summary bounded; the file retains a larger tail.
	if len(content) > 4096 {
		content = content[len(content)-4096:]
	}
	content = strings.ToValidUTF8(content, "�")
	return fmt.Errorf("%w%s\n容器输出末尾:\n%s", cause, details, strings.TrimSpace(content))
}
