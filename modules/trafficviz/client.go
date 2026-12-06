package trafficviz

import (
	"context"
	"fmt"
	"time"
	"zhanghefan123/security_topology/modules/nodecontrol"
)

func (m *Manager) call(ctx context.Context, n Node, path string, data any, result any) error {
	return nodecontrol.Call(ctx, m.host, n.Port, n.Name, path, data, result)
}

type addressSet struct {
	Enabled      bool   `json:"enabled"`
	Service      string `json:"service_address"`
	Destinations map[string]struct {
		IPv6 string `json:"ipv6"`
	} `json:"destinations"`
}
type trafficInfo struct {
	MAB struct {
		Enabled        bool   `json:"enabled"`
		OnDemand       bool   `json:"on_demand"`
		CandidateModel string `json:"candidate_model"`
	} `json:"mab"`
	Unicast struct {
		Networks              []string            `json:"networks"`
		Service               string              `json:"service_address"`
		Measured              bool                `json:"measured_jobs"`
		MappingLeases         bool                `json:"mapping_leases"`
		TCPIPv4Return         bool                `json:"tcp_ipv4_return"`
		SELiRType             string              `json:"selir_type"`
		EPICType              string              `json:"epic_type"`
		MultipathDestinations map[string][]string `json:"multipath_destinations"`
		Destinations          map[string]struct {
			IPv4 string `json:"ipv4"`
		} `json:"destinations"`
	} `json:"unicast"`
	Name        string     `json:"name"`
	Version     int        `json:"job_api_version"`
	Ephemeral   bool       `json:"ephemeral_jobs"`
	SRv6Enabled bool       `json:"srv6_enabled"`
	IPv6        addressSet `json:"ipv6"`
	SRv6        addressSet `json:"srv6"`
}
type remoteJob struct {
	PathProbabilityHistory *PathProbabilityHistory `json:"path_probability_history"`
	State                  string                  `json:"state"`
	Ready                  bool                    `json:"ready"`
	Error                  string                  `json:"error"`
	Result                 struct {
		Status        string  `json:"status"`
		GoodputMbps   float64 `json:"goodput_mbit_s"`
		SentBytes     uint64  `json:"sent_bytes"`
		ReceivedBytes uint64  `json:"received_payload_bytes"`
		Streams       []struct {
			SentPackets uint64 `json:"sent_packets"`
			Error       string `json:"error"`
		} `json:"streams"`
	} `json:"result"`
}

func pause(ctx context.Context, duration time.Duration) error {
	t := time.NewTimer(duration)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
func (m *Manager) waitChecked(ctx context.Context, n Node, id, role string, ready bool, checkRoute func(context.Context) error) (remoteJob, error) {
	var nextCheck time.Time
	for {
		var status remoteJob
		if err := ctx.Err(); err != nil {
			return status, err
		}
		if checkRoute != nil && !time.Now().Before(nextCheck) {
			if err := checkRoute(ctx); err != nil {
				return status, err
			}
			nextCheck = time.Now().Add(time.Second)
		}
		err := m.call(ctx, n, "/trafficJobStatus", map[string]any{"experiment_name": id, "role": role}, &status)
		if err != nil {
			return status, err
		}
		if status.State == "failed" || status.State == "cancelled" {
			return status, fmt.Errorf("%s: %s %s", n.Name, status.State, status.Error)
		}
		if ready && status.Ready {
			return status, nil
		}
		if status.State == "completed" {
			if ready {
				return status, fmt.Errorf("接收任务在就绪前退出")
			}
			if status.Result.Status != "success" {
				return status, fmt.Errorf("%s: 传输未成功完成: %+v", n.Name, status.Result.Streams)
			}
			return status, nil
		}
		if err = pause(ctx, 250*time.Millisecond); err != nil {
			return status, err
		}
	}
}
