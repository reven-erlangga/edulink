import type { E2EConfig } from 'e2e';
import { web } from '@e2e-dev/web';
import { gateway } from 'ai';

export default {
  agents: {
    default: {
      model: gateway('openai/gpt-4o-mini'),
      system: 'You are a thorough QA agent. Verify every outcome.',
    },
  },
  targets: [{
    // Ringan: pakai Lightpanda (CDP) — jalankan `lightpanda serve --port 9222` sebelum test.
    engine: web({
      connect: { cdpEndpoint: async () => 'ws://127.0.0.1:9222' },
    }),
    app: {
      url: process.env.APP_URL ?? 'http://localhost:4321',
    },
  }],
} satisfies E2EConfig;
