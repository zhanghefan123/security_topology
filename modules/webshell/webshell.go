package webshell

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

var (
	webShellProcesses = make(map[int]*shellProcess)
	webShellPidsMu    sync.Mutex
)

type shellProcess struct {
	process *os.Process
	done    chan struct{}
}

type WebShellInfo struct {
	Address string `json:"address"`
	Port    int    `json:"port"`
	Pid     int    `json:"pid"` // 为了方便后续可能进行 webshell 的关闭
}

func StartWebShell(ctx context.Context, addr string, port int, writeable bool, initCommand string, initArgs []string, timeoutMinute int) (*WebShellInfo, error) {
	startGottyCmd := []string{
		"./gotty",
		"-a", addr,
		"-p", strconv.Itoa(port),
		"--timeout", strconv.Itoa(60 * timeoutMinute),
		"--title-format", "WebShell",
	}
	if writeable {
		startGottyCmd = append(startGottyCmd, "-w")
	}
	startGottyCmd = append(startGottyCmd, initCommand)
	startGottyCmd = append(startGottyCmd, initArgs...)
	execCmd := exec.Command(startGottyCmd[0], startGottyCmd[1:]...)
	err := execCmd.Start()
	if err != nil {
		return nil, fmt.Errorf("webshell start failed: %w", err)
	}
	newWebShellInfo := &WebShellInfo{
		Address: addr,
		Port:    port,
		Pid:     execCmd.Process.Pid,
	}
	webShellPidsMu.Lock()
	process := &shellProcess{process: execCmd.Process, done: make(chan struct{})}
	webShellProcesses[newWebShellInfo.Pid] = process
	webShellPidsMu.Unlock()
	go func() {
		_ = execCmd.Wait()
		webShellPidsMu.Lock()
		if webShellProcesses[newWebShellInfo.Pid] == process {
			delete(webShellProcesses, newWebShellInfo.Pid)
		}
		webShellPidsMu.Unlock()
		close(process.done)
	}()
	// Return only when the terminal listener is ready for the iframe to connect.
	readyContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		dialer := net.Dialer{Timeout: 100 * time.Millisecond}
		conn, dialErr := dialer.DialContext(readyContext, "tcp", net.JoinHostPort(addr, strconv.Itoa(port)))
		if dialErr == nil {
			conn.Close()
			return newWebShellInfo, nil
		}
		select {
		case <-readyContext.Done():
			_ = StopWebShell(newWebShellInfo.Pid)
			return nil, fmt.Errorf("webshell listener not ready: %w", readyContext.Err())
		case <-process.done:
			return nil, fmt.Errorf("webshell process exited before accepting connections")
		case <-ticker.C:
		}
	}
}

func StopWebShell(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid web shell pid: %d", pid)
	}

	webShellPidsMu.Lock()
	process := webShellProcesses[pid]
	webShellPidsMu.Unlock()
	if process == nil {
		return nil
	} // Already closed or expired; never kill an untracked PID.
	if err := process.process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("webshell kill failed: %w", err)
	}
	<-process.done
	return nil
}

func StopAllWebShells() error {
	webShellPidsMu.Lock()
	pids := make([]int, 0, len(webShellProcesses))
	for pid := range webShellProcesses {
		pids = append(pids, pid)
	}
	webShellPidsMu.Unlock()
	var errs []error
	for _, pid := range pids {
		if err := StopWebShell(pid); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
