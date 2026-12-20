import type { CodegenConfig } from '@graphql-codegen/cli';

/**
 * GraphQL codegen untuk Client App (plans/03 §3.3).
 *
 * Codegen membaca schema langsung dari backend FastAPI Strawberry yang sedang
 * berjalan. Backend belum ada (Fase 1) — jalankan `make dev` di folder `api/`
 * sebelum menjalankan codegen.
 *
 * Semua response type di-generate; JANGAN tulis manual type yang duplikat
 * dengan schema.
 */
const config: CodegenConfig = {
  schema: process.env.GRAPHQL_SCHEMA_URL ?? 'http://localhost:8000/graphql',
  documents: ['src/**/*.{ts,svelte,astro}'],
  ignoreNoDocuments: true,

  generates: {
    './src/lib/gql/__generated__/': {
      preset: 'client',
      presetConfig: {
        fragmentMasking: false,
      },
      config: {
        // Astro SSR: operasi dijalankan dari server, tidak perlu fetch client
        useTypeImports: true,
        skipTypename: true,
        scalars: {
          Date: 'string',
          DateTime: 'string',
          UUID: 'string',
          JSON: 'unknown',
        },
      },
    },
  },
};

export default config;
