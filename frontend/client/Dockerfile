# syntax=docker/dockerfile:1
FROM alpine:3.20 AS dopbase-cli
ARG TARGETARCH
RUN apk add --no-cache curl tar \
    && curl -fsSL -o /tmp/dopbase.tar.gz "https://github.com/dophq/dopbase/releases/download/0.2.4/dopbase_0.2.4_linux_${TARGETARCH}.tar.gz" \
    && tar -xzf /tmp/dopbase.tar.gz -C /usr/local/bin dopbase \
    && chmod +x /usr/local/bin/dopbase

FROM node:22-bookworm-slim AS build-base
ENV PNPM_HOME=/pnpm PATH=/pnpm:$PATH
RUN corepack enable && corepack prepare pnpm@10.19.0 --activate
WORKDIR /repo
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml .npmrc ./
COPY frontend/client/package.json ./frontend/client/package.json
COPY frontend/packages/ui/package.json ./frontend/packages/ui/package.json

FROM build-base AS prod-deps
RUN pnpm install --frozen-lockfile --prod --filter @edulink/client...

FROM build-base AS builder
RUN pnpm install --frozen-lockfile --filter @edulink/client...
COPY frontend/packages/ui ./frontend/packages/ui
COPY frontend/client ./frontend/client
RUN pnpm --filter @edulink/client build

FROM node:22-bookworm-slim AS runtime
ENV NODE_ENV=production HOST=0.0.0.0 PORT=4321
WORKDIR /app
COPY --from=dopbase-cli /usr/local/bin/dopbase /usr/local/bin/dopbase
COPY --from=prod-deps /repo/node_modules ./node_modules
COPY --from=prod-deps /repo/frontend/client/node_modules ./frontend/client/node_modules
COPY --from=builder /repo/frontend/client/dist ./frontend/client/dist
COPY --from=builder /repo/frontend/client/telemetry.mjs ./frontend/client/telemetry.mjs
COPY --from=builder /repo/frontend/client/package.json ./frontend/client/package.json
COPY --from=builder /repo/frontend/packages/ui/package.json ./frontend/packages/ui/package.json
COPY --from=builder /repo/frontend/packages/ui/src ./frontend/packages/ui/src
COPY frontend/client/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod 755 /usr/local/bin/docker-entrypoint.sh
WORKDIR /app/frontend/client
EXPOSE 4321
HEALTHCHECK --interval=10s --timeout=3s --retries=5 --start-period=20s \
    CMD node -e "fetch('http://127.0.0.1:'+(process.env.PORT||4321)+'/auth/login').then(r=>process.exit(r.status<500?0:1)).catch(()=>process.exit(1))"
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["node", "--import", "./telemetry.mjs", "./dist/server/entry.mjs"]
