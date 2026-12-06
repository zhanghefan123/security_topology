package constellation

import (
	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/geometry"
	"zhanghefan123/security_topology/modules/entities/real_entities/constellation/internal/model"
)

// Public parameter names remain stable while validation lives in model.
type Parameters = model.Parameters
type TimeStampParameter = model.TimeStampParameter
type GroundStationParameters = model.GroundStationParameters
type SatelliteParameters = model.SatelliteParameters
type OrbitConfig = geometry.OrbitConfig

func DefaultOrbitConfig() *OrbitConfig { return geometry.DefaultOrbitConfig() }
