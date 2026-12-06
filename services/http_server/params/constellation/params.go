package constellation

import (
	"fmt"
	"math"
	"time"
)

// PolarISLParams uses degrees; position updates carry latitude in radians.
type PolarISLParams struct {
	Enabled       bool    `json:"enabled" mapstructure:"enabled"`
	EnterLatitude float64 `json:"enter_latitude_deg" mapstructure:"enter_latitude_deg"`
	ExitLatitude  float64 `json:"exit_latitude_deg" mapstructure:"exit_latitude_deg"`
}

func (p *PolarISLParams) Normalize() error {
	if !p.Enabled {
		return nil
	}
	if p.EnterLatitude == 0 && p.ExitLatitude == 0 {
		p.EnterLatitude, p.ExitLatitude = 70, 65
	}
	if math.IsNaN(p.EnterLatitude) || math.IsNaN(p.ExitLatitude) ||
		p.ExitLatitude < 0 || p.EnterLatitude > 90 || p.ExitLatitude >= p.EnterLatitude {
		return fmt.Errorf("polar_isl requires 0 <= exit_latitude_deg < enter_latitude_deg <= 90")
	}
	return nil
}

type SatelliteParams struct {
	Type    int32 `json:"type" mapstructure:"node_type"`
	P2PPort int   `json:"p2p_port" mapstructure:"p2p_base_port"`
	RPCPort int   `json:"rpc_port" mapstructure:"rpc_base_port"`
}

type Params struct {
	LiREnabled               bool            `json:"lir_enabled" mapstructure:"lir_enabled"`
	PolarISL                 PolarISLParams  `json:"polar_isl" mapstructure:"polar_isl"`
	StartTime                string          `json:"start_time" mapstructure:"simulation_start_time"`
	GoStartTime              time.Time       `json:"-" mapstructure:"-"`
	SatelliteConfig          SatelliteParams `json:"satellite_config" mapstructure:"satellite"`
	ISLBandwidth             int             `json:"isl_bandwidth" mapstructure:"inter_satellite_bandwidth_mbps"`
	GSLBandwidth             int             `json:"gsl_bandwidth" mapstructure:"ground_satellite_bandwidth_mbps"`
	SatelliteAvailableGSLs   int             `json:"satellite_available_gsls" mapstructure:"max_ground_links_per_satellite"`
	MinimumElevationAngle    int             `json:"minimum_elevation_angle" mapstructure:"minimum_elevation_angle_deg"`
	TimeStepKey              string          `json:"time_step_key" mapstructure:"etcd_time_step_key"`
	MinimumElevationAngleKey string          `json:"minimum_elevation_angle_key" mapstructure:"etcd_minimum_elevation_angle_key"`
	UpdatePosition           bool            `json:"update_position" mapstructure:"position_updates_enabled"`
}
