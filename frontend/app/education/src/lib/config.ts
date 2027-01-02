import { tenantSlugFromHost } from '@edulink/mobile-core';
import type { ApiConfig } from '@edulink/mobile-core';

/**
 * URL app admin: env dipakai apa adanya di localhost polos; di host tenant
 * (yadika.localhost / yadika.edulink.com) diturunkan dari host yang sama —
 * dev memakai port client 4321, produksi satu origin (tanpa port).
 */
function deriveClientUrl(): string {
  const configured = import.meta.env.VITE_CLIENT_URL as string | undefined;
  const host = window.location.hostname;
  const isTenantHost = host !== 'localhost' && !host.startsWith('login.');
  if (!configured) return 'http://localhost:4321';
  if (!isTenantHost) return configured;
  const { protocol } = window.location;
  const port = window.location.port && window.location.port !== '443' ? ':4321' : '';
  return `${protocol}//${host}${port}`;
}

export const CLIENT_URL: string = deriveClientUrl();

export const CONFIG: ApiConfig = {
  apiUrl: import.meta.env.VITE_API_URL ?? 'http://localhost:3002/graphql',
  // Login/refresh/logout terpusat di BFF client (docs/auth-bff-spa-unification.md).
  bffUrl: CLIENT_URL,
  surface: 'education',
  issuer: import.meta.env.VITE_HYDRA_ISSUER ?? 'http://localhost:4444',
  clientId: 'edulink-education',
  tenant: tenantSlugFromHost(window.location.hostname, import.meta.env.VITE_TENANT_SLUG ?? 'demo'),
  redirectUri: `${window.location.origin}/auth/callback`,
  // Logout berakhir langsung di halaman login tenant (host yang sama) —
  // tanpa layar "Anda sudah keluar / Masuk lagi" di dalam app belajar.
  logoutRedirectUri: `${CLIENT_URL}/auth/login`,
};

// Web Push VAPID (public key). Default = kunci dev yang sama dengan backend.
export const VAPID_PUBLIC_KEY: string =
  (import.meta.env.VITE_VAPID_PUBLIC_KEY as string | undefined) ??
  'BNgsPmmOzII9G838JsOTYwf0r3zzX9mU13WuXR5tf5UcCUjKm4JnH3PaNqfL2GMPSOu6E3eynveiioDVfjEwrCY';
