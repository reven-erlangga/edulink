# syntax=docker/dockerfile:1
# EduLink Communication service — Rust + Rocket chat on MongoDB.
# Build from the apps/communication directory:
#   docker build -t edulink-communication:dev .
# Runtime secrets are fetched by `dopbase run` from the DopBase environment
# `communication/development` (see README.md).

FROM alpine:3.20 AS dopbase-cli
ARG TARGETARCH
RUN apk add --no-cache curl tar \
    && curl -fsSL -o /tmp/dopbase.tar.gz "https://github.com/dophq/dopbase/releases/download/0.2.4/dopbase_0.2.4_linux_${TARGETARCH}.tar.gz" \
    && tar -xzf /tmp/dopbase.tar.gz -C /usr/local/bin dopbase \
    && chmod +x /usr/local/bin/dopbase

FROM rust:1-slim-bookworm AS builder
WORKDIR /src
COPY Cargo.toml Cargo.lock build.rs ./
COPY api ./api
COPY src ./src
RUN cargo build --release --locked

FROM debian:bookworm-slim AS runtime
ENV RUST_LOG=info
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system app && useradd --system --gid app --home-dir /app app
WORKDIR /app
COPY --from=builder /src/target/release/communication /usr/local/bin/communication
COPY --from=dopbase-cli /usr/local/bin/dopbase /usr/local/bin/dopbase
COPY configs ./configs
COPY Rocket.toml ./Rocket.toml
COPY docker-entrypoint.sh ./docker-entrypoint.sh
RUN chmod +x ./docker-entrypoint.sh && chown -R app:app /app
USER app
EXPOSE 8106
HEALTHCHECK --interval=10s --timeout=3s --retries=5 --start-period=20s \
    CMD curl -fsS http://127.0.0.1:8106/healthz || exit 1
ENTRYPOINT ["./docker-entrypoint.sh"]
CMD ["communication"]
