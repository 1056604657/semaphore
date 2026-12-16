FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY api-docs.yml /src/
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS server
ARG GOPROXY=https://proxy.golang.org,direct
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
COPY --from=web /src/api/public/ api/public/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -tags netgo -ldflags "-s -w -X github.com/semaphoreui/semaphore/util.Ver=2.20.26-bcc.1" -o /semaphore ./cli

FROM semaphoreui/semaphore:v2.20.26
COPY --from=server --chmod=755 /semaphore /usr/local/bin/semaphore
COPY ansible/requirements.txt /opt/bcc/requirements.txt
RUN python3 -m pip install --only-binary=:all: --no-cache-dir -r /opt/bcc/requirements.txt
COPY ansible/inventory/cloud.py /opt/bcc/cloud.py
COPY ansible/playbooks/ /opt/bcc/ansible/playbooks/
RUN python3 -I /opt/bcc/cloud.py --help >/dev/null
