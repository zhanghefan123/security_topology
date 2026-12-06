package lifecycle

import (
	"sync"
)

// 拓扑与星座共用执行配置和宿主资源，必须使用同一把锁。
// 业务入口持有锁直到操作结束；底层流程不得重复获取该锁。
var simulationMu sync.RWMutex

var topologyFailure string
var constellationFailure string

func Lock()    { simulationMu.Lock() }
func Unlock()  { simulationMu.Unlock() }
func RLock()   { simulationMu.RLock() }
func RUnlock() { simulationMu.RUnlock() }

// TopologyFailure 要求调用者已持有生命周期读锁或写锁。
func TopologyFailure() string { return topologyFailure }

// SetTopologyFailure 要求调用者已持有生命周期写锁。
func SetTopologyFailure(message string) { topologyFailure = message }

// ConstellationFailure 要求调用者已持有生命周期读锁或写锁。
func ConstellationFailure() string { return constellationFailure }

// SetConstellationFailure 要求调用者已持有生命周期写锁。
func SetConstellationFailure(message string) { constellationFailure = message }
