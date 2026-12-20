/**
 * Klien GraphQL untuk PWA (plans/30): Bearer dari auth store,
 * refresh dan coba ulang sekali bila token ditolak (401 semantically:
 * respons tanpa data + error code token invalid/expired).
 */
import { getAccessToken, refreshTokens, type HydraConfig } from './auth';

export interface ApiConfig extends HydraConfig {
  apiUrl: string;
}

export class ApiError extends Error {
  code: string;
  constructor(message: string, code = 'GAGAL') {
    super(message);
    this.code = code;
  }
}

async function postGraphQL<T>(config: ApiConfig, query: string, variables?: Record<string, unknown>): Promise<T> {
  const token = await getAccessToken(config);
  const res = await fetch(config.apiUrl, {
    method: 'POST',
    headers: {
      'content-type': 'application/json',
      ...(token ? { authorization: `Bearer ${token}` } : {}),
    },
    body: JSON.stringify({ query, variables }),
  });
  if (!res.ok) throw new ApiError(`HTTP ${res.status}`, 'HTTP_ERROR');
  return (await res.json()) as T;
}

export async function gql<T>(config: ApiConfig, query: string, variables?: Record<string, unknown>): Promise<T> {
  const payload = (await postGraphQL<{ data?: T; errors?: Array<{ message: string; extensions?: { code?: string } }> }>(
    config,
    query,
    variables,
  ));
  if (payload.data) return payload.data;

  const firstError = payload.errors?.[0];
  const code = firstError?.extensions?.code ?? '';
  if (code === 'TOKEN_INVALID' || code === 'TOKEN_EXPIRED' || code === 'UNAUTHENTICATED') {
    try {
      await refreshTokens(config);
      const retry = await postGraphQL<{ data?: T; errors?: Array<{ message: string; extensions?: { code?: string } }> }>(
        config,
        query,
        variables,
      );
      if (retry.data) return retry.data;
      throw new ApiError(retry.errors?.[0]?.message ?? 'Gagal memuat data', retry.errors?.[0]?.extensions?.code ?? 'GAGAL');
    } catch (e) {
      if (e instanceof ApiError) throw e;
      throw new ApiError(firstError?.message ?? 'Sesi berakhir', code || 'UNAUTHENTICATED');
    }
  }
  throw new ApiError(firstError?.message ?? 'Gagal memuat data', code || 'GAGAL');
}
