# syntax=docker/dockerfile:1
# IDC 中心机房镜像：多阶段构建（内嵌前端 → Go 程序 → 精简运行时）。
# 构建上下文必须是仓库根目录：docker build -f Dockerfile.idc -t ghcr.io/3ziye/3ygf-netbar/idc .

FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/y-IDC/web
COPY y-IDC/web/package.json y-IDC/web/package-lock.json ./
RUN npm ci
COPY y-IDC/web/ ./
# IDC 前端引用的公共 JS 库（common/js）位于 y-IDC/web 之外，需一并复制
COPY common/js/ /src/common/js/
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src
COPY go.work go.work.sum ./
COPY . .
# 用锁定依赖构建的前端覆盖工作区中的 dist，确保内嵌资源与 CI 一致
COPY --from=web /src/y-IDC/web/dist /src/y-IDC/web/dist
WORKDIR /src/y-IDC
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/y-IDC ./cmd/y-IDC

FROM alpine:3.25 AS runtime
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata && \
    addgroup -S netbar && adduser -S -G netbar -u 10001 netbar && \
    mkdir -p /data && chown -R netbar:netbar /data
WORKDIR /app
COPY --from=build /out/y-IDC /app/y-IDC
ENV NETBAR_IDC_ADDR=:21000 \
    NETBAR_DATA_DIR=/data \
    NETBAR_DB_PATH=/data/idcd.db \
    TZ=Asia/Shanghai
VOLUME ["/data"]
EXPOSE 21000
USER netbar
ENTRYPOINT ["/app/y-IDC"]
