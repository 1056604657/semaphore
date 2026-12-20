# Build with Docker's built-in frontend. Pin the upstream manifest digests
# on the domestic mirror. The three image arguments also accept private mirrors.
ARG NODE_IMAGE=docker.m.daocloud.io/library/node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f
ARG GO_IMAGE=docker.m.daocloud.io/library/golang:1.26.4-alpine@sha256:3ad57304ad93bbec8548a0437ad9e06a455660655d9af011d58b993f6f615648
ARG RUNTIME_IMAGE=docker.m.daocloud.io/semaphoreui/semaphore:v2.20.26@sha256:354676eb4ccf7e0cf136a68bbe59d1bce1dce63d286af84cb212177eecb6e33e
ARG OFFLINE=0

# These two targets are exported by offline.sh. Dependencies must live in
# image layers, not ephemeral BuildKit cache mounts.
FROM ${NODE_IMAGE} AS web-deps
ARG OFFLINE
ARG NPM_REGISTRY=https://registry.npmmirror.com
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN if [ "$OFFLINE" = 1 ]; then \
      test -x node_modules/.bin/vue-cli-service; \
    else \
      npm ci --registry="$NPM_REGISTRY" --replace-registry-host=always --no-fund --no-audit --ignore-scripts \
        && npm cache clean --force; \
    fi

FROM ${GO_IMAGE} AS go-deps
ARG OFFLINE
ARG GOPROXY=https://goproxy.cn
# The first token identifies the signing key. The URL is the network endpoint.
ARG GOSUMDB="sum.golang.org https://goproxy.cn/sumdb/sum.golang.org"
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
COPY pro/go.mod pro/go.sum ./pro/
RUN if [ "$OFFLINE" = 1 ]; then \
      GOPROXY=off go mod verify; \
    else \
      go mod download && go mod verify; \
    fi

FROM web-deps AS frontend
COPY web/ ./
COPY api-docs.yml /src/
RUN --network=none npm_config_offline=true npm run build

FROM go-deps AS backend
COPY api/ api/
COPY cli/ cli/
COPY db/ db/
COPY db_lib/ db_lib/
COPY pkg/ pkg/
COPY pro/ pro/
COPY pro_interfaces/ pro_interfaces/
COPY services/ services/
COPY util/ util/
COPY deployment/company/VERSION ./VERSION
COPY --from=frontend /src/api/public/ ./api/public/
RUN --network=none --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOPROXY=off go build -buildvcs=false -mod=readonly -tags netgo \
      -ldflags="-s -w -X github.com/semaphoreui/semaphore/util.Ver=$(cat VERSION)" \
      -o /out/semaphore ./cli

FROM ${RUNTIME_IMAGE}
# Ansible and Python are already installed in the official runtime.
ARG PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple
ENV PIP_INDEX_URL=${PIP_INDEX_URL} PIP_DISABLE_PIP_VERSION_CHECK=1
COPY --from=backend --chmod=755 /out/semaphore /usr/local/bin/semaphore
