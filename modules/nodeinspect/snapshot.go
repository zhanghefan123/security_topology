// Package nodeinspect reads a single container snapshot without retaining history.
package nodeinspect

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

const maxOutput = 128 * 1024

type TextSection struct {
	Name      string `json:"name"`
	Content   string `json:"content"`
	Error     string `json:"error,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

type Snapshot struct {
	Name        string        `json:"name"`
	ContainerID string        `json:"container_id"`
	Image       string        `json:"image"`
	Status      string        `json:"status"`
	StartedAt   string        `json:"started_at"`
	CapturedAt  time.Time     `json:"captured_at"`
	CPUPercent  *float64      `json:"cpu_percent"`
	MemoryBytes *uint64       `json:"memory_bytes"`
	MemoryLimit uint64        `json:"memory_limit"`
	CPULimit    float64       `json:"cpu_limit"`
	StatsError  string        `json:"stats_error,omitempty"`
	Routes      []TextSection `json:"routes"`
	Configs     []TextSection `json:"configs"`
}

// Read accepts only a container ID already resolved from the active topology.
// configPaths are server-selected public configuration files, never request paths.
func Read(ctx context.Context, cli *client.Client, id string, configPaths []string) (*Snapshot, error) {
	info, err := cli.ContainerInspect(ctx, id)
	if err != nil {
		return nil, err
	}
	s := &Snapshot{Name: strings.TrimPrefix(info.Name, "/"), ContainerID: info.ID,
		CapturedAt: time.Now(), Routes: []TextSection{}, Configs: []TextSection{}}
	if info.Config != nil {
		s.Image = info.Config.Image
	}
	if info.HostConfig != nil {
		s.CPULimit = float64(info.HostConfig.NanoCPUs) / 1e9
		if s.CPULimit == 0 && info.HostConfig.CPUQuota > 0 && info.HostConfig.CPUPeriod > 0 {
			s.CPULimit = float64(info.HostConfig.CPUQuota) / float64(info.HostConfig.CPUPeriod)
		}
	}
	if info.State == nil || !info.State.Running {
		if info.State != nil {
			s.Status = info.State.Status
			s.StartedAt = info.State.StartedAt
		}
		s.StatsError = "容器未运行，无法读取资源、路由和配置快照"
		return s, nil
	}
	s.Status, s.StartedAt = info.State.Status, info.State.StartedAt
	stats, err := cli.ContainerStats(ctx, id, false)
	if err != nil {
		s.StatsError = err.Error()
	} else {
		var data types.StatsJSON
		err = json.NewDecoder(stats.Body).Decode(&data)
		stats.Body.Close()
		if err != nil {
			s.StatsError = err.Error()
		} else {
			s.CPUPercent = cpuPercent(data)
			usage := data.MemoryStats.Usage
			cache := data.MemoryStats.Stats["inactive_file"]
			if v, ok := data.MemoryStats.Stats["total_inactive_file"]; ok {
				cache = v
			}
			if cache < usage {
				usage -= cache
			}
			s.MemoryBytes, s.MemoryLimit = &usage, data.MemoryStats.Limit
		}
	}
	for _, family := range []string{"-4", "-6"} {
		name := "IPv4"
		if family == "-6" {
			name = "IPv6"
		}
		s.Routes = append(s.Routes, commandSection(ctx, cli, id, name, []string{"ip", family, "route", "show", "table", "all"}))
	}
	for _, path := range configPaths {
		s.Configs = append(s.Configs, commandSection(ctx, cli, id, path, []string{"cat", "--", path}))
	}
	return s, nil
}

func cpuPercent(s types.StatsJSON) *float64 {
	current, previous := s.CPUStats, s.PreCPUStats
	if current.SystemUsage <= previous.SystemUsage || current.CPUUsage.TotalUsage < previous.CPUUsage.TotalUsage {
		return nil
	}
	cpus := current.OnlineCPUs
	if cpus == 0 {
		cpus = uint32(len(current.CPUUsage.PercpuUsage))
	}
	if cpus == 0 {
		return nil
	}
	value := float64(current.CPUUsage.TotalUsage-previous.CPUUsage.TotalUsage) /
		float64(current.SystemUsage-previous.SystemUsage) * float64(cpus) * 100
	return &value
}

// Drain the stream while retaining only bounded display text.
type limitedBuffer struct {
	buffer    bytes.Buffer
	truncated bool
}

func (b *limitedBuffer) String() string { return b.buffer.String() }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := maxOutput - b.buffer.Len()
	if len(p) > remaining {
		p = p[:remaining]
		b.truncated = true
	}
	b.buffer.Write(p)
	return n, nil
}

func commandSection(ctx context.Context, cli *client.Client, id, name string, command []string) TextSection {
	s := TextSection{Name: name}
	created, err := cli.ContainerExecCreate(ctx, id, types.ExecConfig{Cmd: command, AttachStdout: true, AttachStderr: true})
	if err != nil {
		s.Error = err.Error()
		return s
	}
	attached, err := cli.ContainerExecAttach(ctx, created.ID, types.ExecStartCheck{})
	if err != nil {
		s.Error = err.Error()
		return s
	}
	defer attached.Close()
	stop := context.AfterFunc(ctx, attached.Close)
	defer stop()
	var stdout, stderr limitedBuffer
	_, err = stdcopy.StdCopy(&stdout, &stderr, attached.Reader)
	s.Content, s.Truncated = stdout.String(), stdout.truncated
	if err != nil && err != io.EOF {
		s.Error = err.Error()
		return s
	}
	state, err := cli.ContainerExecInspect(ctx, created.ID)
	if err != nil {
		s.Error = err.Error()
	} else if state.ExitCode != 0 {
		s.Error = fmt.Sprintf("command exited with %d: %s", state.ExitCode, strings.TrimSpace(stderr.String()))
	}
	return s
}
