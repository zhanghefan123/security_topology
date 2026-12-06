package tle

import "time"

// GetYearAndDay 获取时间的年份和日期
func GetYearAndDay(currentTime time.Time) (int, float64) {
	// TLE epoch is UTC, with Jan 1 = day 1. Do not add the fractional
	// day twice or mix milliseconds into a seconds accumulator.
	utc := currentTime.UTC()
	seconds := float64(utc.Hour()*3600+utc.Minute()*60+utc.Second()) + float64(utc.Nanosecond())/1e9
	return utc.Year() % 100, float64(utc.YearDay()) + seconds/86400
}
