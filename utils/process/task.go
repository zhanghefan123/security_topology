package process

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"zhanghefan123/security_topology/modules/logger"
	fsutil "zhanghefan123/security_topology/utils/fs"
)

// Set once before serving requests. Interactive CLI commands retain their own streams.
var taskLogging *logger.Config
var taskFilesMu sync.Mutex
var activeTaskFiles = map[string]bool{}

func ConfigureTaskLogging(config logger.Config) error {
	directory, err := filepath.Abs(config.TaskDirectory)
	if err != nil {
		return err
	}
	for _, dir := range []string{filepath.Dir(directory), directory} {
		if err := fsutil.MkdirReadable(dir); err != nil {
			return fmt.Errorf("create task log directory: %w", err)
		}
	}
	if err := fsutil.MakeReadableTree(directory); err != nil {
		return err
	}
	config.TaskDirectory = directory
	taskLogging = &config
	return nil
}

// RunTask stores bounded output on disk and keeps only a small failure tail in memory.
// It does not change command arguments, exit status, or interactive CLI execution.
func RunTask(cmd *exec.Cmd, name string) error {
	if taskLogging == nil {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	config := *taskLogging
	taskFilesMu.Lock()
	file, err := os.CreateTemp(config.TaskDirectory, "task-"+time.Now().Format("20060102-150405")+"-*.log")
	if err != nil {
		taskFilesMu.Unlock()
		return fmt.Errorf("create task log: %w", err)
	}
	if err := file.Chmod(0644); err != nil {
		file.Close()
		taskFilesMu.Unlock()
		return fmt.Errorf("set task log permissions: %w", err)
	}
	activeTaskFiles[file.Name()] = true
	taskFilesMu.Unlock()
	output := &taskOutput{file: file, limit: int64(config.TaskMaxSizeMB) * 1024 * 1024}
	defer func() {
		if output.segment != nil {
			_ = output.segment.Close()
		}
		_ = file.Close()
		taskFilesMu.Lock()
		delete(activeTaskFiles, file.Name())
		cleanupTaskLogs(config)
		taskFilesMu.Unlock()
	}()
	// Scratch output is isolated from other tasks; Fabric uses it for JSON/grep checks.
	scratch, err := os.CreateTemp(config.TaskDirectory, "command-*.tmp")
	if err != nil {
		return fmt.Errorf("create command scratch log: %w", err)
	}
	_ = scratch.Close()
	defer os.Remove(scratch.Name())
	if err := os.Chmod(scratch.Name(), 0644); err != nil {
		return fmt.Errorf("set command scratch permissions: %w", err)
	}
	cmd.Env = append(cmd.Environ(), "FABRIC_COMMAND_LOG="+scratch.Name())
	cmd.Stdout, cmd.Stderr = output, output
	log := logger.GetLogger("TASK").WithField("task", filepath.Base(file.Name())).WithField("operation", name).WithField("log", file.Name())
	start := time.Now()
	log.Info("started")
	if err := cmd.Start(); err != nil {
		log.WithError(err).Error("failed to start")
		return fmt.Errorf("start %s (log %s): %w", name, file.Name(), err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			log.WithField("elapsed", time.Since(start).Round(time.Second)).Info("still running")
		case err := <-done:
			entry := log.WithField("elapsed", time.Since(start).Round(time.Millisecond))
			if err != nil {
				entry.WithField("exit_code", cmd.ProcessState.ExitCode()).WithField("tail", strings.ToValidUTF8(string(output.tail), "?")).Error("failed")
				return fmt.Errorf("%s failed (log %s): %w", name, file.Name(), err)
			}
			if output.writeErr != nil {
				entry.WithError(output.writeErr).Error("command completed but log could not be saved")
				return fmt.Errorf("%s completed but writing log failed: %w", name, output.writeErr)
			}
			entry.Info("completed")
			return nil
		}
	}
}

// Keep the beginning in .log. Once full, .log.1 holds the newest bounded segment.
// The truncation marker makes omitted middle output explicit.
type taskOutput struct {
	mu             sync.Mutex
	file           *os.File
	segment        *os.File
	limit, written int64
	tail           []byte
	writeErr       error
}

func (w *taskOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	const tailSize = 4096
	if len(p) >= tailSize {
		w.tail = append(w.tail[:0], p[len(p)-tailSize:]...)
	} else {
		w.tail = append(w.tail, p...)
		if len(w.tail) > tailSize {
			w.tail = append([]byte(nil), w.tail[len(w.tail)-tailSize:]...)
		}
	}
	if w.writeErr != nil {
		return n, nil
	}
	for len(p) > 0 {
		if w.written >= w.limit {
			if w.segment != nil {
				_ = w.segment.Close()
			}
			w.segment, w.writeErr = os.OpenFile(w.file.Name()+".1", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
			if w.writeErr != nil {
				break
			}
			if w.writeErr = w.segment.Chmod(0644); w.writeErr != nil {
				break
			}
			marker := "[output rotated; older middle segments may be omitted]\n"
			_, w.writeErr = io.WriteString(w.segment, marker)
			w.written = int64(len(marker))
		}
		if w.writeErr != nil {
			break
		}
		destination := w.file
		if w.segment != nil {
			destination = w.segment
		}
		length := len(p)
		if int64(length) > w.limit-w.written {
			length = int(w.limit - w.written)
		}
		var count int
		count, w.writeErr = destination.Write(p[:length])
		w.written += int64(count)
		p = p[count:]
		if w.writeErr != nil {
			break
		}
	}
	return n, nil
}

// Caller holds taskFilesMu. Active tasks are never removed; rotation files follow their owner.
func cleanupTaskLogs(config logger.Config) {
	entries, err := os.ReadDir(config.TaskDirectory)
	if err != nil {
		logger.GetLogger("TASK").Warnf("read log retention directory: %v", err)
		return
	}
	var files []os.FileInfo
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "task-") || !strings.HasSuffix(entry.Name(), ".log") || entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() {
			files = append(files, info)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().After(files[j].ModTime()) })
	for index, file := range files {
		path := filepath.Join(config.TaskDirectory, file.Name())
		if index < config.TaskKeepFiles || activeTaskFiles[path] {
			continue
		}
		if err := os.Remove(path); err != nil {
			logger.GetLogger("TASK").Warnf("remove expired task log: %v", err)
			continue
		}
		if err := os.Remove(path + ".1"); err != nil && !os.IsNotExist(err) {
			logger.GetLogger("TASK").Warnf("remove expired rotated log: %v", err)
		}
	}
}
