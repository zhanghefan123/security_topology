package model

import (
	"fmt"
	"math"

	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/geometry"
	"zhanghefan123/security_topology/modules/entities/types"
)

// Parameters -星座参数
type Parameters struct {
	LiREnabled            *bool                     `json:"lir_enabled,omitempty"` // 未指定时沿用后端默认配置
	OrbitConfig           *geometry.OrbitConfig     `json:"orbit_config"`
	OrbitNumber           int                       `json:"orbit_number"`            // 轨道数量
	SatellitePerOrbit     int                       `json:"satellite_per_orbit"`     // 每轨道卫星数量
	GroundStationsParams  []GroundStationParameters `json:"ground_stations"`         // 选择的地面站
	MinimumElevationAngle int                       `json:"minimum_elevation_angle"` // 最小的能够支持的仰角
	TimeStep              int                       `json:"time_step"`               // 时间步长
}

// TimeStampParameter 时间步长参数
type TimeStampParameter struct {
	TimeStep int `json:"time_step"` // 时间步长
}

// GroundStationParameters - 地面站参数
type GroundStationParameters struct {
	Name      string  `json:"name"`      // 地面站的名称
	Longitude float32 `json:"longitude"` // 经度
	Latitude  float32 `json:"latitude"`  // 纬度
}

// SatelliteParameters 卫星参数
type SatelliteParameters struct {
	SatelliteType    types.NetworkNodeType // 卫星的类型
	SatelliteP2PPort int                   // 启始 p2p 端口
	SatelliteRPCPort int                   // 启始 rpc 端口
}

func (p *Parameters) Validate() error {
	if p.OrbitConfig == nil {
		p.OrbitConfig = geometry.DefaultOrbitConfig()
	}
	if err := p.OrbitConfig.Validate(); err != nil {
		return err
	}
	if p.OrbitNumber <= 0 || p.SatellitePerOrbit <= 0 {
		return fmt.Errorf("轨道数量和每轨道卫星数量必须为正整数")
	}
	if p.OrbitNumber > 99999/p.SatellitePerOrbit {
		return fmt.Errorf("TLE 星座总卫星数量不能超过 99999")
	}
	if p.TimeStep <= 0 {
		return fmt.Errorf("时间步长必须为正整数")
	}
	if p.MinimumElevationAngle < 0 || p.MinimumElevationAngle > 90 {
		return fmt.Errorf("最小仰角必须在 0 到 90 度之间")
	}
	names := make(map[string]struct{})
	for _, station := range p.GroundStationsParams {
		if station.Name == "" {
			return fmt.Errorf("地面站名称不能为空")
		}
		if _, exists := names[station.Name]; exists {
			return fmt.Errorf("地面站不能重复: %s", station.Name)
		}
		names[station.Name] = struct{}{}
		// The Web client sends radians. Compare as float32 to allow boundary rounding.
		if math.IsNaN(float64(station.Latitude)) || math.IsNaN(float64(station.Longitude)) || station.Latitude < -float32(math.Pi/2) || station.Latitude > float32(math.Pi/2) || station.Longitude < -float32(math.Pi) || station.Longitude > float32(math.Pi) {
			return fmt.Errorf("地面站坐标不合法: %s", station.Name)
		}
	}
	return nil
}
