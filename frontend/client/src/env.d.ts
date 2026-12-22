/// <reference path="../.astro/types.d.ts" />
/// <reference types="astro/client" />

declare namespace App {
  interface Locals {
    tenant?: import('@/lib/tenant').TenantSummary;
    /** Bahasa UI dari cookie `edulink-locale` (toggle Topbar) — default 'id'. */
    locale?: 'id' | 'en';
    /** Label semester + periode aktif untuk subtitle header sidebar (mis. "Semester 1 · 2026/2027"). */
    activePeriodLabel?: string | null;
  }
}
