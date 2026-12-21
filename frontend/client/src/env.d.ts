/// <reference path="../.astro/types.d.ts" />
/// <reference types="astro/client" />

declare namespace App {
  interface Locals {
    tenant?: import('@/lib/tenant').TenantSummary;
    /** Bahasa UI dari cookie `edulink-locale` (toggle Topbar) — default 'id'. */
    locale?: 'id' | 'en';
  }
}
