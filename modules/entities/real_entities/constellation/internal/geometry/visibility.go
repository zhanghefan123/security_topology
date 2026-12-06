package geometry

import (
	"math"

	"zhanghefan123/security_topology/modules/entities/real_entities/position_info"
)

func SegmentClearsEarth(source, target *position_info.Position, margin float64) bool {
	const a, b = 6378137.0, 6356752.314245179
	convert := func(p *position_info.Position) ([3]float64, bool) {
		if p == nil || p.Altitude <= 0 || math.Abs(p.Latitude) > math.Pi/2+1e-6 || math.Abs(p.Longitude) > math.Pi+1e-6 {
			return [3]float64{}, false
		}
		for _, v := range []float64{p.Latitude, p.Longitude, p.Altitude} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return [3]float64{}, false
			}
		}
		sinLat, cosLat := math.Sincos(p.Latitude)
		sinLon, cosLon := math.Sincos(p.Longitude)
		e2 := 1 - b*b/(a*a)
		n := a / math.Sqrt(1-e2*sinLat*sinLat)
		return [3]float64{(n + p.Altitude) * cosLat * cosLon / (a + margin), (n + p.Altitude) * cosLat * sinLon / (a + margin), (n*(1-e2) + p.Altitude) * sinLat / (b + margin)}, true
	}
	p, ok := convert(source)
	if !ok {
		return false
	}
	q, ok := convert(target)
	if !ok {
		return false
	}
	var d [3]float64
	var dot, length2 float64
	for i := range d {
		d[i] = q[i] - p[i]
		dot += p[i] * d[i]
		length2 += d[i] * d[i]
	}
	if length2 < 1e-20 {
		return false
	}
	t := math.Max(0, math.Min(1, -dot/length2))
	var closest2 float64
	for i := range p {
		v := p[i] + t*d[i]
		closest2 += v * v
	}
	return closest2 > 1+1e-12
}
