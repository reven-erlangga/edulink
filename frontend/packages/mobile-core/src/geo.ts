/** Geofence check-in — satu pembacaan posisi (tanpa tracking latar belakang). */

export interface GeoPosition {
  latitude: number;
  longitude: number;
  accuracyM: number;
}

export type GeoErrorCode =
  | 'LOCATION_PERMISSION_DENIED'
  | 'LOCATION_UNAVAILABLE'
  | 'LOCATION_TIMEOUT'
  | 'LOCATION_UNSUPPORTED';

export class GeoError extends Error {
  code: GeoErrorCode;
  constructor(code: GeoErrorCode, message?: string) {
    super(message ?? code);
    this.name = 'GeoError';
    this.code = code;
  }
}

export function getCurrentPositionOnce(options?: {
  timeoutMs?: number;
  maximumAgeMs?: number;
}): Promise<GeoPosition> {
  const timeoutMs = options?.timeoutMs ?? 10_000;
  const maximumAgeMs = options?.maximumAgeMs ?? 0;
  return new Promise((resolve, reject) => {
    if (typeof navigator === 'undefined' || !navigator.geolocation) {
      reject(new GeoError('LOCATION_UNSUPPORTED', 'Perangkat tidak mendukung lokasi'));
      return;
    }
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        resolve({
          latitude: pos.coords.latitude,
          longitude: pos.coords.longitude,
          accuracyM: Number.isFinite(pos.coords.accuracy) ? Math.round(pos.coords.accuracy) : 0,
        });
      },
      (err) => {
        if (err.code === 1) reject(new GeoError('LOCATION_PERMISSION_DENIED', 'Izin lokasi ditolak'));
        else if (err.code === 3) reject(new GeoError('LOCATION_TIMEOUT', 'Waktu permintaan lokasi habis'));
        else reject(new GeoError('LOCATION_UNAVAILABLE', 'Lokasi tidak tersedia'));
      },
      { enableHighAccuracy: true, timeout: timeoutMs, maximumAge: maximumAgeMs },
    );
  });
}
