"""Helper geofence presensi (plans/31 §6.2) — pure logic, tanpa DB."""
from __future__ import annotations

import math
from dataclasses import dataclass

EARTH_RADIUS_M = 6_371_000.0


@dataclass(frozen=True)
class GeoCheck:
    ok: bool
    distance_m: int | None = None
    reason: str | None = None  # LOCATION_REQUIRED | INVALID_COORDINATES | LOCATION_INACCURATE | OUTSIDE_GEOFENCE


def haversine_m(lat1: float, lon1: float, lat2: float, lon2: float) -> float:
    """Jarak permukaan bumi (meter) antara dua koordinat WGS84."""
    p1, p2 = math.radians(float(lat1)), math.radians(float(lat2))
    dp = math.radians(float(lat2) - float(lat1))
    dl = math.radians(float(lon2) - float(lon1))
    a = math.sin(dp / 2) ** 2 + math.cos(p1) * math.cos(p2) * math.sin(dl / 2) ** 2
    return EARTH_RADIUS_M * 2 * math.atan2(math.sqrt(a), math.sqrt(max(0.0, 1 - a)))


def valid_coordinates(lat: float | None, lng: float | None) -> bool:
    if lat is None or lng is None:
        return False
    try:
        latf, lngf = float(lat), float(lng)
    except (TypeError, ValueError):
        return False
    if not (math.isfinite(latf) and math.isfinite(lngf)):
        return False
    return -90.0 <= latf <= 90.0 and -180.0 <= lngf <= 180.0


def check_geofence(
    *,
    center_lat: float | None,
    center_lng: float | None,
    radius_m: int | None,
    latitude: float | None,
    longitude: float | None,
    accuracy_m: float | None,
    max_accuracy_m: int,
) -> GeoCheck:
    """Verifikasi satu posisi siswa terhadap lingkaran geofence (server-authoritative)."""
    if not valid_coordinates(latitude, longitude):
        return GeoCheck(False, None, "LOCATION_REQUIRED")
    if not valid_coordinates(center_lat, center_lng) or radius_m is None or radius_m <= 0:
        return GeoCheck(False, None, "LOCATION_REQUIRED")
    if accuracy_m is None or not math.isfinite(float(accuracy_m)) or float(accuracy_m) < 0:
        return GeoCheck(False, None, "LOCATION_INACCURATE")
    if max_accuracy_m and max_accuracy_m > 0 and float(accuracy_m) > float(max_accuracy_m):
        return GeoCheck(False, None, "LOCATION_INACCURATE")
    if center_lat is None or center_lng is None or latitude is None or longitude is None:
        return GeoCheck(False, None, "LOCATION_REQUIRED")
    dist = haversine_m(center_lat, center_lng, latitude, longitude)
    dist_rounded = int(round(dist))
    if dist > float(radius_m):
        return GeoCheck(False, dist_rounded, "OUTSIDE_GEOFENCE")
    return GeoCheck(True, dist_rounded, None)
