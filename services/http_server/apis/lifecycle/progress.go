package lifecycle

import (
	"sync"
)

// OperationProgress 描述一次销毁/启动操作的实时进度，供前端轮询渲染进度条。
type OperationProgress struct {
	Operation string `json:"operation"` // "constellation" | "topology"
	Percent   int    `json:"percent"`   // 0-100
	Step      string `json:"step"`      // 当前步骤名称
	Status    string `json:"status"`    // "idle" | "running" | "done" | "failed"
	Message   string `json:"message"`   // 失败时的错误信息
}

var (
	progressMu sync.RWMutex
	progress   = map[string]*OperationProgress{
		"constellation": {Operation: "constellation", Status: "idle"},
		"topology":      {Operation: "topology", Status: "idle"},
	}
)

// ResetProgress 在开始一次启动/销毁前重置进度状态。
func ResetProgress(op string) {
	progressMu.Lock()
	progress[op] = &OperationProgress{Operation: op, Status: "running", Percent: 0}
	progressMu.Unlock()
}

// UpdateProgress 直接更新进度百分比与当前步骤。
func UpdateProgress(op, step string, percent int) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	progressMu.Lock()
	p := progress[op]
	if p == nil {
		p = &OperationProgress{Operation: op}
		progress[op] = p
	}
	p.Status = "running"
	p.Step = step
	p.Percent = percent
	progressMu.Unlock()
}

// FinishProgress 标记一次启动/销毁结束（成功或失败）。
func FinishProgress(op string, status, message string) {
	progressMu.Lock()
	p := progress[op]
	if p == nil {
		p = &OperationProgress{Operation: op}
		progress[op] = p
	}
	p.Status = status
	p.Message = message
	if status == "done" {
		p.Percent = 100
	}
	progressMu.Unlock()
}

// SnapshotProgress 返回指定操作的当前进度。
func SnapshotProgress(op string) OperationProgress {
	progressMu.RLock()
	defer progressMu.RUnlock()
	p := progress[op]
	if p == nil {
		return OperationProgress{Operation: op, Status: "idle"}
	}
	return *p
}

// PercentOf 将 (index, total) 换算成 0-100 的百分比，供销毁阶段的步骤回调使用。
func PercentOf(index, total int) int {
	if total <= 0 {
		return 0
	}
	p := index * 100 / total
	if p > 100 {
		p = 100
	}
	return p
}
