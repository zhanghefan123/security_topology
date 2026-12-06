// Package timing records individual container lifecycle operations without
// turning a large topology start into thousands of INFO log lines.
package timing

import (
	"time"

	"zhanghefan123/security_topology/modules/logger"
)

func Record(name, stage string, started time.Time, err error) {
	entry := logger.GetLogger("CONTAINER").WithField("node", name).
		WithField("stage", stage).
		WithField("elapsed_ms", float64(time.Since(started).Microseconds())/1000)
	if err != nil {
		entry.WithError(err).Warn("container operation failed")
		return
	}
	entry.Debug("container operation completed")
}
