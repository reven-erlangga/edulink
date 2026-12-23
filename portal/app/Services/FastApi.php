<?php

namespace App\Services;

use Illuminate\Support\Facades\Http;

/**
 * Klien FastAPI `/admin/graphql` — PC-5 (cache invalidation from portal).
 *
 * Env: PORTAL_PLATFORM_API_URL (default http://127.0.0.1:8100),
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
            ->withOptions(['proxy' => ['http' => '', 'https' => '', 'no' => ['localhost', '127.0.0.1']]])
            ->timeout(30)
            ->post((string) config('portal.fastapi_url').'/admin/graphql', [
                'query' => 'mutation($t: ID!) { tenantCacheInvalidate(tenantId: $t) }',
                'variables' => ['t' => $tenantId],
            ]);

        return $res->successful();
    }

    /**
     * SaaS admin → pengumuman untuk yayasan (audiens foundation di DB tenant).
     */
    public function createAnnouncement(string $tenantId, string $title, string $body, bool $isPinned = false): bool
    {
        try {
            $token = $this->loginToken();
            if ($token === null) {
                return false;
            }

            $res = Http::withToken($token)
                ->withOptions(['proxy' => ['http' => '', 'https' => '', 'no' => ['localhost', '127.0.0.1']]])
                ->timeout(30)
                ->post((string) config('portal.fastapi_url').'/admin/graphql', [
                    'query' => 'mutation($t: String!, $ti: String!, $b: String!, $p: Boolean!) { createPlatformAnnouncement(tenantId: $t, title: $ti, body: $b, isPinned: $p) }',
                    'variables' => ['t' => $tenantId, 'ti' => $title, 'b' => $body, 'p' => $isPinned],
                ]);

            return $res->successful() && $res->json('data.createPlatformAnnouncement') === true;
        } catch (\Throwable) {
            return false;
        }
    }

    private function loginToken(): ?string
    {
        $res = Http::withOptions(['proxy' => ['http' => '', 'https' => '', 'no' => ['localhost', '127.0.0.1']]])
            ->timeout(30)->post(
            (string) config('portal.fastapi_url').'/admin/graphql',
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
