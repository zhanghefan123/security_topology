package topology

import (
	"zhanghefan123/security_topology/modules/lifecycle/steps"
)

func (t *Topology) runSteps(phase string, plan []steps.Step) error {
	return (steps.Runner{Progress: t.Progress, Infof: topologyLogger.Infof,
		Errorf: topologyLogger.Errorf}).Run(phase, plan)
}
