# syntax=docker/dockerfile:1

# ---------------------------------------------------------------------------
# Stage 1: build
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS builder

ARG TARGETOS
ARG TARGETARCH

WORKDIR /src

# Dependency layer: only invalidated when go.mod/go.sum change.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
  go mod download

COPY . .

# -tags timetzdata embeds the zoneinfo database, which scratch does not carry.
RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
  go build -trimpath -tags timetzdata -ldflags="-s -w" -o /out/api ./cmd/api

# scratch has no shell, so anything the app expects to exist at runtime has to
# be staged here and copied in:
#   /tmp          os.TempDir()
RUN mkdir -p /out/rootfs/tmp /out/rootfs/app \
  && chmod 1777 /out/rootfs/tmp \
  && echo 'app:x:10001:10001::/app:/sbin/nologin' > /out/passwd \
  && echo 'app:x:10001:' > /out/group

# ---------------------------------------------------------------------------
# Stage 2: runtime
# ---------------------------------------------------------------------------
FROM scratch

# Outbound HTTPS (any third-party API) needs the trust store.
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/passwd /etc/passwd
COPY --from=builder /out/group /etc/group
COPY --from=builder --chown=10001:10001 /out/rootfs/ /
COPY --from=builder /out/api /usr/local/bin/

# viper resolves ./config/config.yaml relative to the working directory and
# fails hard if it is missing. Every value is overridable at runtime with
# GO_-prefixed env vars (GO_DATABASE_CONNECTION, GO_HTTP_PORT,
# GO_APP_ENVIRONMENT, ...) — do not bake environment-specific values into
# the image.
COPY --chown=10001:10001 config/config.yaml /app/config/config.yaml

WORKDIR /app
USER 10001:10001

EXPOSE 8000

# No HEALTHCHECK: scratch has no shell or wget to exec. Probe from outside
# (compose `depends_on`, or an orchestrator HTTP probe: /healthz is liveness,
# /readyz is readiness and asks the database).
ENTRYPOINT ["/usr/local/bin/api"]
