# syntax=docker/dockerfile:1
FROM alpine:3.20 AS dopbase-cli
ARG TARGETARCH
RUN apk add --no-cache curl tar \
    && curl -fsSL -o /tmp/dopbase.tar.gz "https://github.com/dophq/dopbase/releases/download/0.2.4/dopbase_0.2.4_linux_${TARGETARCH}.tar.gz" \
    && tar -xzf /tmp/dopbase.tar.gz -C /usr/local/bin dopbase \
    && chmod +x /usr/local/bin/dopbase

FROM php:8.5-cli-alpine
RUN apk add --no-cache icu-libs libzip libpng libjpeg-turbo freetype libpq \
    && apk add --no-cache --virtual .build-deps $PHPIZE_DEPS icu-dev libzip-dev libpng-dev libjpeg-turbo-dev freetype-dev libpq-dev \
    && docker-php-ext-configure gd --with-jpeg --with-freetype \
    && docker-php-ext-install pdo_pgsql pgsql intl zip gd bcmath \
    && apk del .build-deps
COPY --from=composer:2 /usr/bin/composer /usr/bin/composer
COPY --from=dopbase-cli /usr/local/bin/dopbase /usr/local/bin/dopbase
WORKDIR /app
COPY portal/composer.json portal/composer.lock ./
RUN composer install --no-dev --no-scripts --no-autoloader --prefer-dist --no-interaction
COPY portal/ ./
RUN composer dump-autoload --no-dev --optimize --no-scripts \
    && mkdir -p storage/framework/cache/data storage/framework/sessions storage/framework/views storage/logs bootstrap/cache \
    && rm -f bootstrap/cache/*.php \
    && php artisan package:discover --ansi \
    && php artisan filament:upgrade --ansi
COPY portal/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh
EXPOSE 4322
HEALTHCHECK --interval=10s --timeout=3s --retries=5 --start-period=20s \
    CMD wget -q -O /dev/null http://127.0.0.1:4322/up || exit 1
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["php", "artisan", "serve", "--host=0.0.0.0", "--port=4322"]
