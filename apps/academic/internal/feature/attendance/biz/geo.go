package biz

import "math"

const earthRadiusM = 6371000.0

// GeoCheck is the outcome of a server-side geofence verification.
type GeoCheck struct {
	OK        bool
	DistanceM *int
	Reason    string
}

// HaversineM returns surface distance in meters between two WGS84 points.
func HaversineM(lat1, lon1, lat2, lon2 float64) float64 {
	p1, p2 := lat1*math.Pi/180, lat2*math.Pi/180
	dp := (lat2 - lat1) * math.Pi / 180
	dl := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return earthRadiusM * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(math.Max(0, 1-a)))
}

// ValidCoordinates reports valid finite lat/lng bounds.
func ValidCoordinates(lat, lng *float64) bool {
	if lat == nil || lng == nil {
		return false
	}
	la, ln := *lat, *lng
	if math.IsNaN(la) || math.IsInf(la, 0) || math.IsNaN(ln) || math.IsInf(ln, 0) {
		return false
	}
	return la >= -90 && la <= 90 && ln >= -180 && ln <= 180
}

// CheckGeofence verifies a student's coordinates against a center/radius.
func CheckGeofence(centerLat, centerLng *float64, radiusM *int, latitude, longitude, accuracyM *float64, maxAccuracyM int) GeoCheck {
	if !ValidCoordinates(latitude, longitude) {
		return GeoCheck{Reason: "LOCATION_REQUIRED"}
	}
	if !ValidCoordinates(centerLat, centerLng) || radiusM == nil || *radiusM <= 0 {
		return GeoCheck{Reason: "LOCATION_REQUIRED"}
	}
	if accuracyM == nil || math.IsNaN(*accuracyM) || math.IsInf(*accuracyM, 0) || *accuracyM < 0 {
		return GeoCheck{Reason: "LOCATION_INACCURATE"}
	}
	if maxAccuracyM > 0 && *accuracyM > float64(maxAccuracyM) {
		return GeoCheck{Reason: "LOCATION_INACCURATE"}
	}
	dist := HaversineM(*centerLat, *centerLng, *latitude, *longitude)
	rounded := int(math.Round(dist))
	if dist > float64(*radiusM) {
		return GeoCheck{OK: false, DistanceM: &rounded, Reason: "OUTSIDE_GEOFENCE"}
	}
	return GeoCheck{OK: true, DistanceM: &rounded}
}
