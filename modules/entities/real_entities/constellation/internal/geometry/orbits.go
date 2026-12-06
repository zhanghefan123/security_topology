package geometry

import (
	"fmt"
	"math"
)

// Circular-orbit design parameters. Height is a nominal semi-major axis offset
// above the WGS84 equatorial radius; propagated TLE altitude is not constant.
type OrbitConfig struct {
	AltitudeKM     float64 `json:"altitude_km"`
	InclinationDeg float64 `json:"inclination_deg"`
	RAANSpanDeg    float64 `json:"raan_span_deg"`
	PhaseOffsetDeg float64 `json:"phase_offset_deg"`
}

func DefaultOrbitConfig() *OrbitConfig {
	// Preserve the former 0.0695-day orbit to displayed precision.
	return &OrbitConfig{AltitudeKM: 762.304154, InclinationDeg: 90, RAANSpanDeg: 180}
}

func (p *OrbitConfig) Validate() error {
	for _, value := range []float64{p.AltitudeKM, p.InclinationDeg, p.RAANSpanDeg, p.PhaseOffsetDeg} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("轨道参数必须为有限数值")
		}
	}
	if p.AltitudeKM < 200 || p.AltitudeKM > 2000 {
		return fmt.Errorf("近圆低轨星座的标称高度必须为 200–2000 km")
	}
	if p.InclinationDeg < 0 || p.InclinationDeg > 180 {
		return fmt.Errorf("轨道倾角必须为 0–180°")
	}
	if p.RAANSpanDeg != 180 && p.RAANSpanDeg != 360 {
		return fmt.Errorf("轨道面分布范围必须为 180° 或 360°")
	}
	if p.PhaseOffsetDeg < 0 || p.PhaseOffsetDeg >= 360 {
		return fmt.Errorf("相邻轨道相位差必须为 0°（含）至 360°（不含）")
	}
	return nil
}

func (p *OrbitConfig) MeanMotion() float64 {
	const muKM = 398600.4418
	a := 6378.137 + p.AltitudeKM
	return math.Sqrt(muKM/(a*a*a)) * 86400 / (2 * math.Pi)
}

func TLEAngle(degrees float64) float64 {
	// Normalize after rounding as well, so 359.99999 is not emitted as 360.
	return math.Mod(math.Round(math.Mod(degrees, 360)*1e4)/1e4+360, 360)
}
