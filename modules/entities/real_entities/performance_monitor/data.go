package performance_monitor

import (
	"sync"
	"time"
)

type BlockHeightInfo struct {
	TimeStamp   time.Time
	BlockHeight int64
}

type TcpConnectedAndHalfConnectedInfo struct {
	TcpConnected     int64
	TcpHalfConnected int64
}

type TimeoutInfo struct {
	Timestamp    time.Time
	TimeoutCount int64
}

type BlackListCountInfo struct {
	Timestamp      time.Time
	BlackListCount int64
}

var (
	PerformanceMonitorMapping   = map[string]*PerformanceMonitor{}
	performanceMonitorMappingMu sync.RWMutex

	MutexForHeightRecorder = sync.Mutex{}
	BlockHeightRecorder    = make(map[string][]*BlockHeightInfo)

	MutexForTcpRecorder                  = sync.Mutex{}
	TcpConnectedAndHalfConnectedRecorder = make(map[string][]*TcpConnectedAndHalfConnectedInfo)

	MutexForTimeoutRecorder = sync.Mutex{}
	TimeoutRecorder         = make(map[string][]*TimeoutInfo)

	MutexForBlackListCountRecorder = sync.Mutex{}
	BlackListCountRecorder         = make(map[string][]*BlackListCountInfo)
)

// setPerformanceMonitor 将监控器登记到映射中
func setPerformanceMonitor(name string, pm *PerformanceMonitor) {
	performanceMonitorMappingMu.Lock()
	PerformanceMonitorMapping[name] = pm
	performanceMonitorMappingMu.Unlock()
}

// LookupPerformanceMonitor 按容器名查询监控器
func LookupPerformanceMonitor(name string) (*PerformanceMonitor, bool) {
	performanceMonitorMappingMu.RLock()
	pm, ok := PerformanceMonitorMapping[name]
	performanceMonitorMappingMu.RUnlock()
	return pm, ok
}

// performanceMonitorNames 返回映射中的容器名快照
func performanceMonitorNames() []string {
	performanceMonitorMappingMu.RLock()
	defer performanceMonitorMappingMu.RUnlock()
	names := make([]string, 0, len(PerformanceMonitorMapping))
	for name := range PerformanceMonitorMapping {
		names = append(names, name)
	}
	return names
}

// performanceMonitorSnapshot 返回监控器指针快照，供 ticker 等场景在锁外发送信号
func performanceMonitorSnapshot() []*PerformanceMonitor {
	performanceMonitorMappingMu.RLock()
	defer performanceMonitorMappingMu.RUnlock()
	snapshot := make([]*PerformanceMonitor, 0, len(PerformanceMonitorMapping))
	for _, pm := range PerformanceMonitorMapping {
		snapshot = append(snapshot, pm)
	}
	return snapshot
}

// ResetPerformanceMonitorMapping 清空监控器映射
func ResetPerformanceMonitorMapping() {
	performanceMonitorMappingMu.Lock()
	PerformanceMonitorMapping = make(map[string]*PerformanceMonitor)
	performanceMonitorMappingMu.Unlock()
}

func InitializeRecorderForContainer(containerName string) {
	BlockHeightRecorder[containerName] = make([]*BlockHeightInfo, 0)
	TcpConnectedAndHalfConnectedRecorder[containerName] = make([]*TcpConnectedAndHalfConnectedInfo, 0)
	TimeoutRecorder[containerName] = make([]*TimeoutInfo, 0)
	BlackListCountRecorder[containerName] = make([]*BlackListCountInfo, 0)
}
