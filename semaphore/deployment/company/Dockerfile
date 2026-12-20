# Use the built-in Dockerfile frontend. An external syntax image needs a registry.
ARG NODE_IMAGE=node:24-alpine
ARG GO_IMAGE=golang:1.26.4-alpine
ARG RUNTIME_IMAGE=semaphoreui/semaphore:v2.20.26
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
      npm ci --registry="$NPM_REGISTRY" --no-fund --no-audit --ignore-scripts \
        && npm cache clean --force; \
    fi

FROM ${GO_IMAGE} AS go-deps
ARG OFFLINE
ARG GOPROXY=https://goproxy.cn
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
