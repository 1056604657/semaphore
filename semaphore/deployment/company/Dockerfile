FROM node:24-alpine AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci --no-fund --no-audit --ignore-scripts
COPY web/ ./
COPY api-docs.yml /src/
RUN npm run build

FROM golang:1.26.4-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
COPY pro/go.mod pro/go.sum ./pro/
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY api/ api/
COPY cli/ cli/
COPY db/ db/
COPY db_lib/ db_lib/
COPY pkg/ pkg/
COPY pro/ pro/
COPY pro_interfaces/ pro_interfaces/
COPY services/ services/
COPY util/ util/
COPY --from=frontend /src/api/public/ ./api/public/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -tags netgo -ldflags="-s -w -X github.com/semaphoreui/semaphore/util.Ver=2.20.26-ops.12" -o /out/semaphore ./cli

FROM semaphoreui/semaphore:v2.20.26
COPY --from=backend --chmod=755 /out/semaphore /usr/local/bin/semaphore
