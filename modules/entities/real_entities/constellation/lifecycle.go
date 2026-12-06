package constellation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/errdefs"
	"github.com/vishvananda/netlink"

	"zhanghefan123/security_topology/configs"
	routing "zhanghefan123/security_topology/modules/controller"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/services/etcd"
	"zhanghefan123/security_topology/modules/entities/real_entities/services/position"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/lifecycle/steps"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/modules/nodestartup"
	"zhanghefan123/security_topology/modules/trafficviz"
	"zhanghefan123/security_topology/modules/webshell"
)

// runtimeResources owns tasks and resources for one constellation lifetime.
// Startup/removal are serialized by the HTTP lifecycle lock. stateMu guards
// controller/traffic publication and createdLinks while workers are running.
type runtimeResources struct {
	workers                 sync.WaitGroup
	cancel                  context.CancelFunc
	controllers             []routing.Worker
	traffic                 *trafficviz.Manager
	createdLinks            map[string]struct{}
	etcdService             *etcd.EtcdNode
	abstractEtcdService     *node.AbstractNode
	positionService         *position.PositionService
	abstractPositionService *node.AbstractNode
}

// launch must only be called before stopBackgroundWorkers starts waiting.
func (r *runtimeResources) launch(run func()) {
	r.workers.Add(1)
	go func() {
		defer r.workers.Done()
		run()
	}()
}

func (c *Constellation) runSteps(phase string, plan []steps.Step) error {
	return (steps.Runner{Progress: c.Progress, Infof: constellationLogger.Infof,
		Errorf: constellationLogger.Errorf}).Run(phase, plan)
}

// Remove cleans up both a running constellation and a partially completed start.
// Only known container IDs and successfully created host links are removed.
// Keep failed resources tracked so the next explicit stop can retry.
func (c *Constellation) Remove() error {
	c.stopBackgroundWorkers()
	var failures []error
	// A topology and a constellation cannot run concurrently. Close any node
	// terminals before removing this constellation's containers.
	if err := webshell.StopAllWebShells(); err != nil {
		failures = append(failures, fmt.Errorf("close constellation webshells: %w", err))
	}
	nodes := []*node.AbstractNode{c.resources.abstractPositionService}
	nodes = append(nodes, c.SatelliteAbstractNodes...)
	nodes = append(nodes, c.GroundStationAbstractNodes...)
	nodes = append(nodes, c.resources.abstractEtcdService)

	linkNames := make([]string, 0, len(c.resources.createdLinks))
	for name := range c.resources.createdLinks {
		linkNames = append(linkNames, name)
	}
	total := len(nodes) + len(linkNames)
	processed := 0
	report := func(step string) {
		processed++
		if c.Progress != nil {
			c.Progress(step, processed, total)
		}
	}

	for _, abstract := range nodes {
		report("清理容器")
		if abstract == nil {
			continue
		}
		normal, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if normal.ContainerId != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			err = c.client.ContainerRemove(ctx, normal.ContainerId, dockerTypes.ContainerRemoveOptions{Force: true})
			cancel()
			if err != nil && !errdefs.IsNotFound(err) {
				failures = append(failures, fmt.Errorf("remove %s: %w", normal.ContainerName, err))
				continue
			}
			normal.ContainerId = ""
			normal.Status = types.NetworkNodeStatus_Logic
		}
		// Never remove the entire shared configuration root.
		if normal.ContainerName == "" || filepath.Base(normal.ContainerName) != normal.ContainerName {
			continue
		}
		root := configs.TopConfiguration.PathConfig.ConfigGeneratePath
		if root == "" {
			continue
		}
		root, err = filepath.Abs(root)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if root == filepath.Dir(root) {
			failures = append(failures, fmt.Errorf("refusing to remove generated files under filesystem root"))
			continue
		}
		directory := filepath.Join(root, normal.ContainerName)
		rel, err := filepath.Rel(root, directory)
		if err != nil || rel == "." || rel == ".." || filepath.Base(rel) != rel {
			failures = append(failures, fmt.Errorf("invalid generated directory for %s", normal.ContainerName))
			continue
		}
		if err := os.RemoveAll(directory); err != nil {
			failures = append(failures, fmt.Errorf("remove generated files for %s: %w", normal.ContainerName, err))
		}
	}
	for _, name := range linkNames {
		report(fmt.Sprintf("删除链路 %s", name))
		link, err := netlink.LinkByName(name)
		if err != nil {
			var absent netlink.LinkNotFoundError
			if errors.As(err, &absent) {
				delete(c.resources.createdLinks, name)
				continue
			}
			failures = append(failures, err)
			continue
		}
		if err := netlink.LinkDel(link); err != nil {
			failures = append(failures, err)
		} else {
			delete(c.resources.createdLinks, name)
		}
	}
	return errors.Join(failures...)
}

func (c *Constellation) CloseClients() {
	if c.EtcdClient != nil {
		if err := c.EtcdClient.Close(); err != nil {
			constellationLogger.Warnf("close etcd client: %v", err)
		}
	}
	if c.client != nil {
		if err := c.client.Close(); err != nil {
			constellationLogger.Warnf("close Docker client: %v", err)
		}
	}
}

// stopBackgroundWorkers leaves containers and links available for failure inspection.
func (c *Constellation) stopBackgroundWorkers() {
	c.stateMu.RLock()
	traffic := c.resources.traffic
	c.stateMu.RUnlock()
	if traffic != nil {
		traffic.Close()
	}
	if c.resources.cancel != nil {
		c.resources.cancel()
	}
	c.resources.workers.Wait()
	c.stateMu.Lock()
	c.resources.controllers = nil
	c.stateMu.Unlock()
}

func (c *Constellation) prepareNetworkStartup() error {
	return nodestartup.Prepare(c.routingNodes(), nodeconfig.NetworkStartupConstellation)
}
func (c *Constellation) checkNodeProcesses() error {
	return nodestartup.CheckProcesses(c.client, c.routingNodes())
}
func (c *Constellation) publishNetworkReady() error {
	return nodestartup.PublishReady(c.client, c.routingNodes())
}
func (c *Constellation) waitNodeServices() error {
	return nodestartup.WaitServices(c.client, c.routingNodes())
}
func (c *Constellation) startupFailure(cause error) error {
	all := c.routingNodes()
	if c.resources.abstractEtcdService != nil {
		all = append(all, c.resources.abstractEtcdService)
	}
	if c.resources.abstractPositionService != nil {
		all = append(all, c.resources.abstractPositionService)
	}
	return nodestartup.Failure(c.client, all, cause)
}

// PreserveStartupFailure stops topology mutations without deleting evidence.
func (c *Constellation) PreserveStartupFailure() {
	c.Progress = nil
	c.stopBackgroundWorkers()
}
