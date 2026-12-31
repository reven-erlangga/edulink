/** Shared GraphQL API client for backend API tests and app fixture setup. */
import { DEMO_PASSWORD, DEMO_SUBDOMAIN, URLS } from './env';

export interface GraphQLError {
  message: string;
  extensions?: { code?: string; [key: string]: unknown };
}

export interface GraphQLResponse<T = Record<string, any>> {
  data?: T;
  errors?: GraphQLError[];
}

export class EdulinkApi {
  constructor(readonly endpoint: string = URLS.api) {}

  async request<T = Record<string, any>>(
    query: string,
    variables?: Record<string, unknown>,
    token?: string,
  ): Promise<GraphQLResponse<T>> {
    const res = await fetch(this.endpoint, {
      method: 'POST',
      headers: {
        'content-type': 'application/json',
        ...(token ? { authorization: `Bearer ${token}` } : {}),
      },
      body: JSON.stringify({ query, variables }),
    });
    return (await res.json()) as GraphQLResponse<T>;
  }

  async gql<T = Record<string, any>>(
    query: string,
    variables?: Record<string, unknown>,
    token?: string,
  ): Promise<T> {
    const res = await this.request<T>(query, variables, token);
    if (res.errors?.length) {
      throw new Error(`GraphQL error [${res.errors[0]?.extensions?.code ?? 'ERROR'}]: ${res.errors[0]?.message}`);
    }
    return (res.data ?? {}) as T;
  }

  async login(
    email: string,
    password: string = DEMO_PASSWORD,
    subdomain: string = DEMO_SUBDOMAIN,
  ): Promise<string> {
    const res = await this.request<{ authLogin?: { accessToken: string } }>(
      'mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }',
      { a: { subdomain, email, password } },
    );
    const token = res.data?.authLogin?.accessToken;
    if (!token) {
      throw new Error(`Login failed for ${email}: ${JSON.stringify(res.errors ?? res.data)}`);
    }
    return token;
  }
}

export const api = new EdulinkApi();

/** Browser localStorage token payload expected by teacher/education apps. */
export function appSessionToken(accessToken: string): string {
  return JSON.stringify({
    accessToken,
    refreshToken: '',
    expiresAt: Math.floor(Date.now() / 1000) + 840,
    tenant: DEMO_SUBDOMAIN,
  });
}

export function uniqueMark(prefix = 'E2E'): string {
  return `${prefix}-${Date.now()}`;
}
