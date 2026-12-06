package constellation

import (
	"fmt"
	"math"
	"time"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/geometry"
	"zhanghefan123/security_topology/modules/entities/types"
)

const islRecoveryMarginMeters = 1000.0

// visibilityState is guarded by the constellation stateMu; its transitions
// and kernel operations are driven by the position watcher.
type visibilityState struct {
	states  map[*link.AbstractLink]*islState
	pending map[*link.AbstractLink]struct{}
	frameAt time.Time
	epoch   time.Time
	ready   chan struct{}
}

type islState struct {
	operation    link.OperationalState
	blocked      bool
	connected    bool
	polarBlocked bool
	earthBlocked bool
	reason       string
	retryAt      time.Time
}

// Close all candidate ISLs before starting controllers. Unknown positions must
// not produce a connected graph or a usable data-plane link at startup.
func (c *Constellation) InitializeISLVisibility() error {
	if configs.TopConfiguration.StartTopologyParams.ServicesConfig.PositionUpdateConfig.Interval <= 0 {
		return fmt.Errorf("位置更新间隔必须为正秒数")
	}
	c.stateMu.Lock()
	if c.visibility.states != nil {
		c.stateMu.Unlock()
		return nil
	}
	c.visibility.states = make(map[*link.AbstractLink]*islState)
	c.visibility.pending = make(map[*link.AbstractLink]struct{})
	c.visibility.epoch = time.Now()
	c.visibility.ready = make(chan struct{})
	for _, l := range c.AllSatelliteLinks {
		c.visibility.states[l] = &islState{blocked: true, earthBlocked: true, reason: "等待完整位置快照"}
		c.setISLGraphLinkLocked(l, false)
	}
	c.stateMu.Unlock()
	for _, l := range c.AllSatelliteLinks {
		if err := c.visibility.states[l].operation.Set(l, false); err != nil {
			return fmt.Errorf("initialize ISL %d down: %w", l.Id, err)
		}
	}
	return nil
}

func (c *Constellation) positionMaxAge() time.Duration {
	interval := configs.TopConfiguration.StartTopologyParams.ServicesConfig.PositionUpdateConfig.Interval
	return time.Duration(max(10, 3*interval+5)) * time.Second
}

// Coordinates use the same WGS84 cartographic convention as Cesium. Scaling
// ECEF by ellipsoid radii turns segment/ellipsoid intersection into the minimum
// distance from a segment to the unit sphere. Only t in [0,1] is considered.

// Called by the satellite frame watcher, including its expiry/retry timer.
// Polar exclusion and Earth occultation have independent hysteresis states.
func (c *Constellation) updateISLVisibilityLocked() {
	cfg := configs.TopConfiguration.StartTopologyParams.ConstellationConfig.PolarISL
	fresh := !c.visibility.frameAt.IsZero() && time.Since(c.visibility.frameAt) <= c.positionMaxAge()
	graphChanged := false
	for l, state := range c.visibility.states {
		source, target := c.ContainerNameToPosition[l.SourceContainerName], c.ContainerNameToPosition[l.TargetContainerName]
		state.polarBlocked = state.polarBlocked && cfg.Enabled
		if cfg.Enabled && l.Type == types.NetworkLinkType_InterOrbitSatelliteLink && source != nil && target != nil {
			x, y := math.Abs(source.Latitude)*180/math.Pi, math.Abs(target.Latitude)*180/math.Pi
			if x >= cfg.EnterLatitude || y >= cfg.EnterLatitude {
				state.polarBlocked = true
			} else if x <= cfg.ExitLatitude && y <= cfg.ExitLatitude {
				state.polarBlocked = false
			}
		}
		margin := 0.0
		if state.earthBlocked {
			margin = islRecoveryMarginMeters
		}
		state.earthBlocked = !fresh || !geometry.SegmentClearsEarth(source, target, margin)
		blocked := state.earthBlocked || state.polarBlocked
		state.reason = ""
		if !fresh {
			state.reason = "位置快照缺失或过期"
		} else if state.earthBlocked {
			state.reason = "地球遮挡或未达到恢复余量"
		} else if state.polarBlocked {
			state.reason = "极区限制"
		}
		if blocked == state.blocked {
			continue
		}
		state.blocked = blocked
		state.retryAt = time.Time{}
		c.visibility.pending[l] = struct{}{}
		if blocked {
			state.connected = false
			c.setISLGraphLinkLocked(l, false)
			graphChanged = true
		}
	}
	if graphChanged {
		c.notifyRoutingControllersLocked()
	}
}

func (c *Constellation) setISLGraphLinkLocked(l *link.AbstractLink, connected bool) {
	l.Status = connected
	if connected {
		c.ConstellationGraph.SetEdge(c.ConstellationGraph.NewEdge(l.SourceNode, l.TargetNode))
		c.ConstellationGraph.SetEdge(c.ConstellationGraph.NewEdge(l.TargetNode, l.SourceNode))
	} else {
		c.ConstellationGraph.RemoveEdge(l.SourceNode.ID(), l.TargetNode.ID())
		c.ConstellationGraph.RemoveEdge(l.TargetNode.ID(), l.SourceNode.ID())
	}
}

func (c *Constellation) applyISLVisibility() {
	c.stateMu.RLock()
	pending := make(map[*link.AbstractLink]bool, len(c.visibility.pending))
	for l := range c.visibility.pending {
		if state := c.visibility.states[l]; !time.Now().Before(state.retryAt) {
			pending[l] = !state.blocked
		}
	}
	c.stateMu.RUnlock()
	// The same watcher owns all state transitions and kernel operations.
	for l, up := range pending {
		if c.ServiceContext.Err() != nil {
			return
		}
		// A slow Netlink retry batch must not reopen links after its position
		// frame expires. The next watcher tick closes the remaining old links.
		c.stateMu.Lock()
		if up && time.Since(c.visibility.frameAt) > c.positionMaxAge() {
			state := c.visibility.states[l]
			state.blocked, state.earthBlocked, state.connected = true, true, false
			state.reason = "位置快照过期"
			c.setISLGraphLinkLocked(l, false)
			c.notifyRoutingControllersLocked()
			up = false
		}
		c.stateMu.Unlock()
		if err := c.visibility.states[l].operation.Set(l, up); err != nil {
			c.stateMu.Lock()
			c.visibility.states[l].retryAt = time.Now().Add(time.Second)
			c.stateMu.Unlock()
			constellationLogger.Warnf("ISL %s <-> %s up=%t: %v (will retry)", l.SourceContainerName, l.TargetContainerName, up, err)
			continue
		}
		c.stateMu.Lock()
		c.visibility.states[l].connected = up
		c.setISLGraphLinkLocked(l, up)
		delete(c.visibility.pending, l)
		c.notifyRoutingControllersLocked()
		reason := c.visibility.states[l].reason
		c.stateMu.Unlock()
		constellationLogger.Infof("ISL %s <-> %s up=%t reason=%s", l.SourceContainerName, l.TargetContainerName, up, reason)
	}
}

// Use this one decision for rendering, controller adjacency, and traffic maps.
// The geometric guard also covers the interval while kernel ACKs are pending.
func (c *Constellation) islAvailableLocked(l *link.AbstractLink) bool {
	s := c.visibility.states[l]
	return s != nil && !s.blocked && s.connected && !c.visibility.frameAt.IsZero() &&
		time.Since(c.visibility.frameAt) <= c.positionMaxAge() &&
		geometry.SegmentClearsEarth(c.ContainerNameToPosition[l.SourceContainerName], c.ContainerNameToPosition[l.TargetContainerName], 0)
}
