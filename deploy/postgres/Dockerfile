# Postgres 17 with pgvector and pg_textsearch (BM25).
#
# pg_textsearch ships prebuilt Debian packages per Postgres major and per CPU, so
# this image installs the release instead of compiling it. Each download is pinned
# by SHA-256: a moved or replaced release asset fails the build instead of
# shipping silently. Bumping the version means updating the version and both sums
# (the release page lists them as the asset digests).
#
# The extension must be preloaded, hence the CMD: without
# shared_preload_libraries the bm25 access method is not available.
FROM alpine:3.20 AS fetch
ARG TARGETARCH
ARG PG_TEXTSEARCH_VERSION=1.6.1
ARG PG_TEXTSEARCH_SHA256_AMD64=d94b3efa913381ef62f6ac49ee7d89d672794275a94e817cf0d1bc8bb30c33e0
ARG PG_TEXTSEARCH_SHA256_ARM64=8669cb8ef590664dea17b9628f248fa4115093b3c8b784a0fd2c032c492021df
RUN apk add --no-cache curl unzip
RUN set -eu; \
    case "${TARGETARCH}" in \
      amd64) sha="${PG_TEXTSEARCH_SHA256_AMD64}" ;; \
      arm64) sha="${PG_TEXTSEARCH_SHA256_ARM64}" ;; \
      *) echo "pg_textsearch has no prebuilt package for '${TARGETARCH}'" >&2; exit 1 ;; \
    esac; \
    curl -fsSL -o /tmp/pgts.zip \
      "https://github.com/timescale/pg_textsearch/releases/download/v${PG_TEXTSEARCH_VERSION}/pg-textsearch-v${PG_TEXTSEARCH_VERSION}-pg17-${TARGETARCH}.zip"; \
    echo "${sha}  /tmp/pgts.zip" | sha256sum -c -; \
    mkdir /out; unzip -j /tmp/pgts.zip -d /out

# Trixie, not the default bookworm tag: the prebuilt package needs glibc >= 2.38
# and bookworm ships 2.36, so the server refuses to start with
# "GLIBC_2.38 not found".
# pgvector is pinned too, by version and digest: the floating pg17 tag brought a new
# major in with an ordinary rebuild. After raising it, run `cortexiq memoryspace
# upgrade` on existing installations.
FROM pgvector/pgvector:1.0.0-pg17-trixie@sha256:5b07d56d9dff59b4dcfa6bb385f1870c9c4a2f30389bab4444e8d361e0739061
COPY --from=fetch /out/*.deb /tmp/
# dpkg, not apt: the image carries no package lists and the only dependency
# (postgresql-17) is already installed, so nothing needs the network.
RUN dpkg -i /tmp/pg-textsearch-*.deb && rm -f /tmp/*.deb
CMD ["postgres", "-c", "shared_preload_libraries=pg_textsearch"]
