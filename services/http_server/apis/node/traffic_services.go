package node

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
	"golang.org/x/sys/unix"

	abstractnode "zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	topologyentity "zhanghefan123/security_topology/modules/entities/real_entities/topology"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

// GetTrafficServices discovers configured traffic services, including ground stations.
// It does not start, modify or stop the user's topology.
func GetTrafficServices(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	var all []*abstractnode.AbstractNode
	kind := "topology"
	if instance := constellationentity.ConstellationInstance; instance != nil {
		if lifecycle.ConstellationFailure() != "" {
			c.JSON(http.StatusConflict, gin.H{"message": lifecycle.ConstellationFailure()})
			return
		}
		kind = "constellation"
		all = append(all, instance.SatelliteAbstractNodes...)
		all = append(all, instance.GroundStationAbstractNodes...)
	} else if instance := topologyentity.Instance; instance != nil {
		all = instance.AllAbstractNodes
	} else {
		c.JSON(http.StatusConflict, gin.H{"message": "no running topology or constellation"})
		return
	}
	nodes := make(map[string]gin.H)
	minMTU := 0
	for _, abstract := range all {
		if c.Request.Context().Err() != nil {
			return
		}
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
			return
		}
		mtu, err := trafficNodeMTU(n.Pid, fmt.Sprintf("%s%d_idx", types.GetPrefix(n.Type), n.Id))
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"message": fmt.Sprintf("%s: %v", n.ContainerName, err)})
			return
		}
		if mtu > 0 && (minMTU == 0 || mtu < minMTU) {
			minMTU = mtu
		}
		port, err := nodeconfig.TrafficControlPort(n.Config)
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
			return
		}
		if port == 0 {
			continue
		}
		nodes[n.ContainerName] = gin.H{"port": port, "srv6_enabled": n.Config.Node["enable_srv6"] == "true",
			"lir_enabled": n.Config.Node["lir_dynamic"] == "true", "graph_node_id": int(abstract.ID() + 1),
			"routing_mode": n.Config.SRv6.Mode, "transports": []string{"TCP", "UDP"}, "job_api_version": 1}
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "kind": kind, "nodes": nodes,
		"routing_node_count": len(all), "min_link_mtu": minMTU})
}

func trafficNodeMTU(pid int, prefix string) (int, error) {
	if pid <= 0 {
		return 0, fmt.Errorf("container is not running")
	}
	ns, err := netns.GetFromPid(pid)
	if err != nil {
		return 0, err
	}
	defer ns.Close()
	h, err := netlink.NewHandleAt(ns, unix.NETLINK_ROUTE)
	if err != nil {
		return 0, err
	}
	defer h.Close()
	if err := h.SetSocketTimeout(time.Second); err != nil {
		return 0, err
	}
	links, err := h.LinkList()
	if err != nil {
		return 0, err
	}
	mtu := 0
	for _, l := range links {
		a := l.Attrs()
		if strings.HasPrefix(a.Name, prefix) && a.MTU > 0 && (mtu == 0 || a.MTU < mtu) {
			mtu = a.MTU
		}
	}
	return mtu, nil
}
