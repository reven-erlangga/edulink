# Auth unification: BFF cookie custody + one-time handoff code

Status: accepted (implemented on `feat/auth-bff-spa-unification`)
Surfaces: admin client (`frontend/client`, Astro SSR BFF), teacher PWA
(`frontend/app/teacher`), education PWA (`frontend/app/education`), shared
client code in `frontend/packages/mobile-core`.

## Decision

**One-time code handoff with BFF-held httpOnly refresh cookie.** The client
BFF is the single login entry point and the only custodian of refresh and
ID tokens for every surface:

1. Every surface starts login at the BFF
   (`GET /api/auth/hydra/start?surface=<surface>`, or the shared credentials
   page `/auth/login` when Hydra authorize is disabled). There is no
   direct-to-Hydra PKCE flow in the SPAs anymore.
2. After credentials login or the Hydra callback, the BFF stores
   access/refresh/ID tokens in httpOnly session cookies (existing client
   behavior) and redirects the browser to the surface app with a
   **single-use, 60-second handoff code in the URL fragment**
   (`/auth/callback#handoff=<code>[&next=<path>]`). Fragments are not sent
   to servers or written to access logs.
3. The SPA exchanges the code once at `POST /api/auth/handoff` and keeps
   the returned access token **in memory only**. Refresh and ID tokens are
   never returned to SPA JavaScript.
4. Reloads and token expiry recover through
   `POST /api/auth/refresh` (httpOnly refresh cookie, CSRF double-submit),
   which rotates cookies server-side and returns only a fresh access token
   to memory. `POST /api/auth/logout` (JSON mode) revokes server-side,
   clears all session cookies, and returns the Hydra RP-logout URL.
5. Session operations (list/revoke/change-password) use the same cookie
   credentials + CSRF header from every surface — no Bearer tokens are
   read from browser storage anywhere.

The admin client surface keeps its existing full-cookie SSR behavior
(unchanged); it simply shares the same cookie names, refresh path, and
logout handler.

## Alternatives considered

### Full BFF cookie (SPA never sees an access token)

All SPA traffic (GraphQL, SSE chat, uploads, CBT) would have to be proxied
through the BFF so the access token never reaches browser JS. Rejected for
this change: the SPAs call the GraphQL gateway directly, stream chat over
SSE, and upload media/CBT blobs; a generic streaming proxy is a large,
risky change to realtime paths, and the security gain over handoff +
memory-only access tokens is marginal (any XSS that can call the BFF with
cookies can already act through the proxied endpoints either way).

### Status quo (direct Hydra PKCE + localStorage tokens in SPAs)

Rejected: refresh tokens readable by any script on the SPA origin
(localStorage), a second login implementation to maintain in
`mobile-core`, and divergent refresh/logout semantics per surface.

## Consequences / follow-ups

- The handoff store is in-memory in the BFF process (single instance).
  Multi-instance deployments need a shared store (e.g. Redis) before
  scaling the client tier horizontally.
- Cross-subdomain production deployments must set `AUTH_COOKIE_DOMAIN`
  (e.g. `.edulink.id`) so the refresh cookie is sent to the BFF from SPA
  origins; without it cookies stay host-only (correct for same-host dev
  ports). The auth API CORS guard already allowlists the configured SPA
  origins.
- Existing SPA sessions in localStorage are invalidated on deploy:
  `mobile-core` clears the legacy key on boot and users log in once
  through the BFF.
- Access tokens remain in JS memory by necessity (direct GraphQL calls);
  they are short-lived (~15 min), never persisted, and lost on reload —
  reload silently re-mints one via the refresh cookie.
