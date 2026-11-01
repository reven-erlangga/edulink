<?php

namespace App\Services;

use Illuminate\Support\Facades\Http;

/**
 * Klien FastAPI `/admin/graphql` — PC-5 (cache invalidation from portal).
 *
 * Env: PORTAL_PLATFORM_API_URL (default http://localhost:8100),
 *      PORTAL_PLATFORM_API_EMAIL / PORTAL_PLATFORM_API_PASSWORD (superadmin).
 */
class FastApi
{
    public function invalidateTenantCache(string $tenantId): bool
    {
        $token = $this->loginToken();
        if ($token === null) {
            return false;
        }

        $res = Http::withToken($token)
            ->timeout(8)
            ->post((string) config('portal.fastapi_url') . '/admin/graphql', [
                'query' => 'mutation($t: ID!) { tenantCacheInvalidate(tenantId: $t) }',
                'variables' => ['t' => $tenantId],
            ]);
        return $res->successful();
    }

    private function loginToken(): ?string
    {
        $res = Http::timeout(8)->post(
            (string) config('portal.fastapi_url') . '/admin/graphql',
            [
                'query' => 'mutation($e: String!, $p: String!) { platformLogin(email: $e, password: $p) }',
                'variables' => [
                    'e' => (string) config('portal.fastapi_admin_email'),
                    'p' => (string) config('portal.fastapi_admin_password'),
                ],
            ]);
        return $res->json('data.platformLogin');
    }
}
