/// <reference lib="webworker" />
// Entry tipis: logika service worker bersama ada di @edulink/mobile-core/pwa.
import { initServiceWorker } from '@edulink/mobile-core/pwa';

declare let self: ServiceWorkerGlobalScope & {
  __WB_MANIFEST: Array<{ url: string; revision?: string | null }>;
};

initServiceWorker(self, self.__WB_MANIFEST || []);
