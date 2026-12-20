/** Penyedia konfigurasi API bersama (di-set sekali saat boot oleh tiap app). */
import type { ApiConfig } from './api';

let apiConfig: ApiConfig | null = null;

export function setApiConfig(config: ApiConfig): void {
  apiConfig = config;
}

export function getApiConfig(): ApiConfig {
  if (!apiConfig) throw new Error('API config belum diinisialisasi (panggil setApiConfig saat boot)');
  return apiConfig;
}
