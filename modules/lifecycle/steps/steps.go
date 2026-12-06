// Package steps executes ordered lifecycle phases without owning their resources.
package steps

import (
	"fmt"
	"strings"
	"time"
)

type Step struct {
	Name    string
	Enabled bool
	Run     func() error
}

type Runner struct {
	Progress func(name string, index, total int)
	Infof    func(string, ...interface{})
	Errorf   func(string, ...interface{})
}

// Run preserves declaration order, stops on the first error and leaves cleanup
// and idempotency to the resource owner. Disabled steps do not advance progress.
func (r Runner) Run(phase string, plan []Step) error {
	total := 0
	for _, step := range plan {
		if step.Enabled {
			total++
		}
	}
	index := 0
	for _, step := range plan {
		if !step.Enabled {
			continue
		}
		index++
		if r.Progress != nil {
			r.Progress(step.Name, index, total)
		}
		started := time.Now()
		if err := step.Run(); err != nil {
			if r.Errorf != nil {
				r.Errorf("%s step [%s] failed elapsed=%s: %s", phase, step.Name, time.Since(started).Round(time.Millisecond), err)
			}
			return fmt.Errorf("%s step %s: %w", phase, step.Name, err)
		}
		if r.Infof != nil {
			r.Infof("BASE %s STEP (%d/%d) => %s step [%s] success elapsed=%s", strings.ToUpper(phase), index, total, phase, step.Name, time.Since(started).Round(time.Millisecond))
		}
	}
	return nil
}
