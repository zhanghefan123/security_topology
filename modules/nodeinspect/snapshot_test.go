package nodeinspect

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

func TestSnapshotReadsResourcesAndFixedCommands(t *testing.T) {
	commands := map[string][]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/v1.43")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case path == "/containers/node/json":
			fmt.Fprint(w, `{"Id":"node","Name":"/ChainMakerNode-1","State":{"Running":true,"Status":"running"},"Config":{"Image":"chainmaker:test"},"HostConfig":{"NanoCpus":2000000000}}`)
		case path == "/containers/node/stats":
			if r.URL.Query().Get("stream") != "0" {
				t.Error("snapshot must not stream")
			}
			fmt.Fprint(w, `{"cpu_stats":{"cpu_usage":{"total_usage":200},"system_cpu_usage":2000,"online_cpus":4},"precpu_stats":{"cpu_usage":{"total_usage":100},"system_cpu_usage":1000},"memory_stats":{"usage":4096,"limit":8192,"stats":{"inactive_file":1024}}}`)
		case path == "/containers/node/exec":
			var request types.ExecConfig
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			id := fmt.Sprintf("exec%d", len(commands))
			commands[id] = request.Cmd
			fmt.Fprintf(w, `{"Id":%q}`, id)
		case strings.HasSuffix(path, "/start"):
			conn, buffer, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.Close()
			fmt.Fprint(buffer, "HTTP/1.1 101 UPGRADED\r\nContent-Type: application/vnd.docker.raw-stream\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
			buffer.Flush()
			stdcopy.NewStdWriter(conn, stdcopy.Stdout).Write([]byte("snapshot output\n"))
		case strings.HasPrefix(path, "/exec/") && strings.HasSuffix(path, "/json"):
			fmt.Fprint(w, `{"ExitCode":0,"Running":false}`)
		default:
			t.Errorf("unexpected Docker call: %s %s", r.Method, path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cli, err := client.NewClientWithOpts(client.WithHost(strings.Replace(server.URL, "http://", "tcp://", 1)), client.WithVersion("1.43"))
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	snapshot, err := Read(context.Background(), cli, "node", []string{"/configuration/node_config.json"})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.CPUPercent == nil || *snapshot.CPUPercent != 40 || *snapshot.MemoryBytes != 3072 || snapshot.CPULimit != 2 {
		t.Fatalf("incorrect resource snapshot: %+v", snapshot)
	}
	if len(snapshot.Routes) != 2 || len(snapshot.Configs) != 1 || len(commands) != 3 {
		t.Fatalf("missing sections: %+v", snapshot)
	}
	for _, section := range append(snapshot.Routes, snapshot.Configs...) {
		if section.Error != "" || section.Content != "snapshot output\n" {
			t.Fatalf("bad command result: %+v", section)
		}
	}
	if got := strings.Join(commands["exec0"], " "); got != "ip -4 route show table all" {
		t.Fatal(got)
	}
	if got := strings.Join(commands["exec2"], " "); got != "cat -- /configuration/node_config.json" {
		t.Fatal(got)
	}
}

func TestCPUUnavailableDoesNotUnderflow(t *testing.T) {
	s := types.StatsJSON{}
	if cpuPercent(s) != nil {
		t.Fatal("missing sample must not appear as zero usage")
	}
	s.CPUStats.SystemUsage, s.PreCPUStats.SystemUsage = 200, 100
	s.CPUStats.CPUUsage.TotalUsage, s.PreCPUStats.CPUUsage.TotalUsage = 1, 100
	if cpuPercent(s) != nil {
		t.Fatal("reset counter must not underflow")
	}
}

func TestOutputIsBounded(t *testing.T) {
	var buffer limitedBuffer
	payload := []byte(strings.Repeat("x", maxOutput+100))
	n, err := buffer.Write(payload)
	if err != nil || n != len(payload) || !buffer.truncated || len(buffer.String()) != maxOutput {
		t.Fatal("output was not capped and drained")
	}
}
