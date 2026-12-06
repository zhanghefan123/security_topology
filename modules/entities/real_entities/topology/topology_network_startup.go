package topology

import (
	"fmt"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/nodestartup"
)

// Only nodes running lir_node/bootstrap.node participate; other images keep their own readiness checks.
func (t *Topology) prepareNetworkStartup() error {
	var managed []*node.AbstractNode
	for _, abstract := range t.AllAbstractNodes {
		if abstract == nil {
			return fmt.Errorf("cannot prepare network startup for a nil node")
		}
		kind := types.NormalizeNodeType(abstract.Type)
		if kind == types.NetworkNodeType_Router || (kind == types.NetworkNodeType_ChainMakerNode && t.chainMakerUsesNativeP2P()) {
			managed = append(managed, abstract)
		}
	}
	return nodestartup.Prepare(managed, nodeconfig.NetworkStartupStatic)
}

func (t *Topology) checkNodeProcesses() error {
	return nodestartup.CheckProcesses(t.client, t.AllAbstractNodes)
}
func (t *Topology) publishNetworkReady() error {
	return nodestartup.PublishReady(t.client, t.AllAbstractNodes)
}
func (t *Topology) waitNodeServices() error {
	return nodestartup.WaitServices(t.client, t.AllAbstractNodes)
}
func (t *Topology) startupFailure(cause error) error {
	all := append([]*node.AbstractNode{}, t.AllAbstractNodes...)
	if t.abstractEtcdService != nil {
		all = append(all, t.abstractEtcdService)
	}
	return nodestartup.Failure(t.client, all, cause)
}
