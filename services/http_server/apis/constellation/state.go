package constellation

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zhanghefan123/security_topology/configs"
	constellationentity "zhanghefan123/security_topology/modules/entities/real_entities/constellation"
	"zhanghefan123/security_topology/services/http_server/apis/lifecycle"
)

func GetState(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	instance := constellationentity.ConstellationInstance
	if instance == nil {
		lirEnabled := false
		if defaults := configs.TopConfiguration.DefaultStartTopologyParams; defaults != nil {
			lirEnabled = defaults.ConstellationConfig.LiREnabled
		}
		c.JSON(http.StatusOK, gin.H{"state": "down", "constellation_defaults": gin.H{"lir_enabled": lirEnabled}})
		return
	}
	if lifecycle.ConstellationFailure() != "" {
		c.JSON(http.StatusOK, gin.H{"state": "failed", "cleanup_required": true, "message": lifecycle.ConstellationFailure()})
		return
	}
	names := make([]string, 0, len(instance.GroundStations))
	for _, station := range instance.GroundStations {
		names = append(names, station.RealName)
	}
	c.JSON(http.StatusOK, gin.H{"state": "up", "constellation_params": gin.H{
		"orbit_number": instance.OrbitNumber, "satellite_per_orbit": instance.SatellitePerOrbit,
		"orbit_config":    instance.OrbitConfig,
		"lir_enabled":     instance.LiREnabled != nil && *instance.LiREnabled,
		"ground_stations": names, "minimum_elevation_angle": instance.MinimumElevationAngle, "time_step": instance.TimeStep,
	}})
}

func GetPositions(c *gin.Context) {
	lifecycle.RLock()
	defer lifecycle.RUnlock()
	instance := constellationentity.ConstellationInstance
	if instance == nil || lifecycle.ConstellationFailure() != "" {
		c.JSON(http.StatusConflict, gin.H{"status": "down", "message": "星座尚未运行或需要清理"})
		return
	}
	positions, isls, gsls := instance.RuntimeSnapshot()
	c.JSON(http.StatusOK, gin.H{"positions": positions, "isls": isls, "gsls": gsls})
}
