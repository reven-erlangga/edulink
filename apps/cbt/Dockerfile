# syntax=docker/dockerfile:1
# EduLink CBT service — Flask + PostgreSQL.
FROM alpine:3.20 AS dopbase-cli
ARG TARGETARCH
RUN apk add --no-cache curl tar \
    && curl -fsSL -o /tmp/dopbase.tar.gz "https://github.com/dophq/dopbase/releases/download/0.2.4/dopbase_0.2.4_linux_${TARGETARCH}.tar.gz" \
    && tar -xzf /tmp/dopbase.tar.gz -C /usr/local/bin dopbase \
    && chmod +x /usr/local/bin/dopbase

FROM python:3.12-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system app && useradd --system --gid app --home-dir /app app
WORKDIR /app
COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt
COPY app ./app
COPY configs ./configs
COPY migrations ./migrations
COPY run.py ./
COPY --from=dopbase-cli /usr/local/bin/dopbase /usr/local/bin/dopbase
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod 755 /usr/local/bin/docker-entrypoint.sh && chown -R app:app /app
USER app
EXPOSE 8109
HEALTHCHECK --interval=10s --timeout=3s --retries=5 --start-period=20s \
    CMD curl -fsS http://127.0.0.1:8109/healthz || exit 1
ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["python", "run.py"]
