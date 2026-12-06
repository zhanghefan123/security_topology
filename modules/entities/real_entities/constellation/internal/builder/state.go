package builder

import (
	"time"

	"github.com/c-robinson/iplib/v2"
	"gonum.org/v1/gonum/graph/simple"

	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/model"
	"zhanghefan123/security_topology/modules/entities/real_entities/ground_station"
	"zhanghefan123/security_topology/modules/entities/real_entities/satellites"
	constellationparams "zhanghefan123/security_topology/services/http_server/params/constellation"
	networkparams "zhanghefan123/security_topology/services/http_server/params/network"
)

// State contains the logical topology built before services start.
// Runtime mutations are still serialized by the owning constellation's stateMu.
type State struct {
	*model.Parameters
	*model.SatelliteParameters
	Ipv4SubNets                []iplib.Net4
	Ipv6SubNets                []iplib.Net6
	GroundStations             []*ground_station.GroundStation
	Satellites                 []*satellites.Satellite
	SatelliteAbstractNodes     []*node.AbstractNode
	GroundStationAbstractNodes []*node.AbstractNode
	ConstellationGraph         *simple.DirectedGraph
	AllGroundSatelliteLinks    []*link.AbstractLink
	AllSatelliteLinks          []*link.AbstractLink
	AllGroundSatelliteLinksMap map[string]*link.AbstractLink
	AllSatelliteLinksMap       map[string]map[string]*link.AbstractLink
	NetworkInterfaces          int
}

func NewState(parameters *model.Parameters, satellite *model.SatelliteParameters) *State {
	return &State{Parameters: parameters, SatelliteParameters: satellite,
		Satellites: []*satellites.Satellite{}, SatelliteAbstractNodes: []*node.AbstractNode{},
		ConstellationGraph: simple.NewDirectedGraph(),
		AllSatelliteLinks:  []*link.AbstractLink{}, AllGroundSatelliteLinks: []*link.AbstractLink{},
		AllSatelliteLinksMap:       map[string]map[string]*link.AbstractLink{},
		AllGroundSatelliteLinksMap: map[string]*link.AbstractLink{}}
}

// Builder receives configuration explicitly and mutates only State.
type Builder struct {
	*State
	StartTime     time.Time
	Network       networkparams.Params
	Constellation constellationparams.Params
}
