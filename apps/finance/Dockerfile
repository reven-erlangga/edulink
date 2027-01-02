# syntax=docker/dockerfile:1
# EduLink Finance service — Spring Boot 3 + Java 21 + PostgreSQL.
FROM alpine:3.20 AS dopbase-cli
ARG TARGETARCH
RUN apk add --no-cache curl tar \
    && curl -fsSL -o /tmp/dopbase.tar.gz "https://github.com/dophq/dopbase/releases/download/0.2.4/dopbase_0.2.4_linux_${TARGETARCH}.tar.gz" \
    && tar -xzf /tmp/dopbase.tar.gz -C /usr/local/bin dopbase \
    && chmod +x /usr/local/bin/dopbase

FROM maven:3.9-eclipse-temurin-21 AS builder
WORKDIR /src
COPY pom.xml ./
RUN --mount=type=cache,target=/root/.m2 mvn -q -DskipTests dependency:go-offline
COPY src ./src
RUN --mount=type=cache,target=/root/.m2 mvn -q -DskipTests package

FROM eclipse-temurin:21-jre-alpine AS runtime
ENV JAVA_OPTS=""
RUN apk add --no-cache ca-certificates tzdata curl \
    && addgroup -S app && adduser -S app -G app
WORKDIR /app
COPY --from=builder /src/target/finance-0.1.0.jar /app/app.jar
COPY --from=dopbase-cli /usr/local/bin/dopbase /usr/local/bin/dopbase
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod 755 /usr/local/bin/docker-entrypoint.sh && chown -R app:app /app
USER app
EXPOSE 8108
HEALTHCHECK --interval=10s --timeout=3s --retries=5 --start-period=25s \
    CMD curl -fsS http://127.0.0.1:8108/healthz || exit 1
ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["sh", "-c", "java $JAVA_OPTS -jar /app/app.jar"]
