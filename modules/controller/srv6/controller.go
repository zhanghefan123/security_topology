// Package srv6 implements the constellation's centralized, event-driven SRv6
// control plane. It does not consume FRR routes or require an IGP.
package srv6

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vishvananda/netlink"
	routing "zhanghefan123/security_topology/modules/controller"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

const interfaceName = "sr0"

// Node adds only SRv6 configuration to the shared endpoint/runtime identity.
type Node struct {
	routing.Node
	Config nodeconfig.SRv6
}

type interfaceState struct {
	index int
	up    bool
}
type addressKey struct {
	index   int
	address string
}
type nodeState struct {
	*Node
	routes             *routeTable
	localRoute         netlink.Route
	interfaces         map[string]interfaceState
	configured         map[string]int
	addresses          map[addressKey]struct{}
	lastAddressRefresh time.Time
	generation         uint64
	prepared           bool
	boundOnce          bool
	stopWatch          func()
	watchFailed        atomic.Bool
}

type Controller struct {
	Nodes        []Node
	Snapshot     func() []routing.Link
	ResolvePID   func(context.Context, string) (int, error)
	LogError     func(error)
	LogInfo      func(string)
	states       []*nodeState
	byName       map[string]*nodeState
	edges        map[string]edge
	paths        map[string]map[string][]edge
	users        map[string]map[string]bool
	boot         uint64
	nextSID      uint32
	mu           sync.Mutex
	wake         chan struct{}
	cancelPlan   context.CancelFunc
	version      uint64
	watchEnabled bool
}

// Notify is safe under the constellation lock and from Netlink callbacks. It
// never reads the topology or waits for route I/O. A newer event cancels an old
// plan, including any not-yet-submitted Netlink writes.
func (c *Controller) Notify() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.version++
	if c.cancelPlan != nil {
		c.cancelPlan()
	}
	if c.wake != nil {
		select {
		case c.wake <- struct{}{}:
		default:
		}
	}
}

func (c *Controller) Start(ctx context.Context) (err error) {
	if c.Snapshot == nil {
		return fmt.Errorf("SRv6 controller requires a topology snapshot")
	}
	c.mu.Lock()
	c.wake = make(chan struct{}, 1)
	c.mu.Unlock()
	var seed [8]byte
	if _, err = rand.Read(seed[:]); err != nil {
		return err
	}
	c.boot = binary.BigEndian.Uint64(seed[:])
	c.byName = map[string]*nodeState{}
	c.edges = map[string]edge{}
	c.paths = map[string]map[string][]edge{}
	c.users = map[string]map[string]bool{}
	defer func() {
		if err != nil {
			c.close()
		}
	}()
	for i := range c.Nodes {
		n := &nodeState{Node: &c.Nodes[i]}
		if _, exists := c.byName[n.Name]; exists {
			return fmt.Errorf("duplicate SRv6 node %s", n.Name)
		}
		c.states = append(c.states, n)
		c.byName[n.Name] = n
	}
	if err = c.parallel(ctx, func(ctx context.Context, n *nodeState) error { return c.prepare(ctx, n) }); err != nil {
		return err
	}
	if err = c.reconcile(ctx); err != nil {
		return err
	}
	c.watchEnabled = true
	for _, n := range c.states {
		if err = c.watch(n); err != nil {
			return err
		}
	}
	c.info(fmt.Sprintf("central SRv6 controller started: %d nodes, no OSPF dependency", len(c.states)))
	return nil
}

func (c *Controller) Run(ctx context.Context) {
	defer c.close()
	retry := time.NewTicker(time.Second)
	defer retry.Stop()
	repair := time.NewTicker(30 * time.Second)
	defer repair.Stop()
	dirty := false
	lastError := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
			// Coalesce a burst of veth creation/deletion notifications.
			timer := time.NewTimer(20 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			for len(c.wake) > 0 {
				<-c.wake
			}
			dirty = true
		case <-retry.C:
			// Only cheap namespace identity checks here, no route-table polling
			// and no path calculation when the topology is unchanged.
			for _, n := range c.states {
				if n.routes == nil || !n.routes.current() || !n.prepared || n.watchFailed.Load() {
					dirty = true
				}
			}
		case <-repair.C:
			dirty = true // also repairs lost notifications/external route deletion
		}
		if !dirty {
			continue
		}
		err := c.reconcile(ctx)
		dirty = err != nil
		if err != nil && !errors.Is(err, context.Canceled) {
			if err.Error() != lastError && c.LogError != nil {
				c.LogError(err)
			}
			lastError = err.Error()
		} else if err == nil {
			lastError = ""
		}
	}
}

func (c *Controller) reconcile(parent context.Context) error {
	c.mu.Lock()
	ctx, cancel := context.WithCancel(parent)
	c.cancelPlan = cancel
	version := c.version
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.cancelPlan = nil; c.mu.Unlock(); cancel() }()
	// A failed node is excluded from the graph so its neighbors can still
	// reroute. Recovery is retried independently on the next maintenance tick.
	var unavailable []error
	for _, n := range c.states {
		if err := ctx.Err(); err != nil {
			return err
		}
		if n.routes == nil || !n.routes.current() || !n.prepared {
			if err := c.prepare(ctx, n); err != nil {
				c.closeNode(n)
				unavailable = append(unavailable, fmt.Errorf("%s: %w", n.Name, err))
				continue
			}
		}
		if c.watchEnabled && (n.stopWatch == nil || n.watchFailed.Load()) {
			if err := c.watch(n); err != nil {
				unavailable = append(unavailable, err)
			}
		}
		if err := c.readInterfaces(n); err != nil {
			c.closeNode(n)
			unavailable = append(unavailable, fmt.Errorf("%s interfaces: %w", n.Name, err))
		}
	}
	links := c.Snapshot()
	if err := ctx.Err(); err != nil {
		return err
	}
	changed, sources, err := c.compute(links)
	if err != nil {
		return err
	}
	plans, err := c.makePlans()
	if err != nil {
		return err
	}
	// Install guards, adjacency addresses, peer host routes and End.X actions
	// everywhere before any ingress is switched to their new SID lists.
	if err = c.parallel(ctx, func(ctx context.Context, n *nodeState) error {
		if !n.prepared {
			return nil
		}
		p := plans[n.Name]
		if err := c.installAddresses(n, p.addresses); err != nil {
			return err
		}
		return n.routes.Apply(ctx, p.dependencies, false)
	}); err != nil {
		return err
	}
	if err = c.parallel(ctx, func(ctx context.Context, n *nodeState) error {
		if !n.prepared {
			return nil
		}
		return n.routes.Apply(ctx, plans[n.Name].all(), false)
	}); err != nil {
		return err
	}
	// No old dependencies are deleted while an ingress update has failed.
	if err = c.parallel(ctx, func(ctx context.Context, n *nodeState) error {
		if !n.prepared {
			return nil
		}
		p := plans[n.Name]
		if err := n.routes.Apply(ctx, p.all(), true); err != nil {
			return err
		}
		return c.removeAddresses(n, p.addresses)
	}); err != nil {
		return err
	}
	if changed {
		c.info(fmt.Sprintf("topology version %d: %d directed links, recomputed %d sources, incremental routes applied", version, len(c.edges), sources))
	}
	return errors.Join(unavailable...)
}

func (c *Controller) parallel(ctx context.Context, action func(context.Context, *nodeState) error) error {
	jobs := make(chan *nodeState)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []error
	for i := 0; i < min(4, len(c.states)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range jobs {
				if ctx.Err() != nil {
					continue
				}
				if err := action(ctx, n); err != nil {
					mu.Lock()
					failures = append(failures, fmt.Errorf("%s: %w", n.Name, err))
					mu.Unlock()
				}
			}
		}()
	}
sendJobs:
	for _, n := range c.states {
		select {
		case <-ctx.Done():
			break sendJobs
		case jobs <- n:
		}
	}
	close(jobs)
	wg.Wait()
	return errors.Join(append(failures, ctx.Err())...)
}

func (c *Controller) closeNode(n *nodeState) {
	if n.stopWatch != nil {
		n.stopWatch()
		n.stopWatch = nil
	}
	if n.routes != nil {
		n.routes.Close()
		n.routes = nil
	}
	n.prepared = false
	n.interfaces = map[string]interfaceState{}
}

func (c *Controller) close() {
	for _, n := range c.states {
		c.closeNode(n)
	}
}

func (c *Controller) info(message string) {
	if c.LogInfo != nil {
		c.LogInfo(message)
	}
}
