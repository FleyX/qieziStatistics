FROM --platform=$BUILDPLATFORM node:24-slim AS frontend
WORKDIR /src/qiezi_front
COPY qiezi_front/package*.json ./
RUN npm ci --no-audit --no-fund
COPY qiezi_front/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/qiezi/ cmd/qiezi/
COPY cmd/qiezi-migrate/ cmd/qiezi-migrate/
COPY internal/ internal/
COPY qiezi_front/*.go qiezi_front/
COPY --from=frontend /src/qiezi_front/dist/ qiezi_front/dist/
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -tags frontend -o /qiezi ./cmd/qiezi \
    && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /qiezi-migrate ./cmd/qiezi-migrate \
    && mkdir -p /runtime/tmp && chmod 1777 /runtime/tmp

FROM scratch
COPY --from=backend /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=backend /runtime/ /
COPY --from=backend /qiezi /qiezi
COPY --from=backend /qiezi-migrate /qiezi-migrate
USER 65532:65532
EXPOSE 13433
HEALTHCHECK --interval=10s --timeout=3s --start-period=30s CMD ["/qiezi", "healthcheck"]
ENTRYPOINT ["/qiezi"]
