# syntax=docker/dockerfile:1

# ---- 阶段 1：构建前端（Vue 3 + Vite）----
FROM node:20-alpine AS frontend
WORKDIR /web
# 先拷锁文件利用缓存：依赖未变则跳过 npm ci
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build          # 产出 /web/dist，供 go:embed 嵌入

# ---- 阶段 2：编译 Go 二进制（前端已内嵌）----
FROM golang:1.26-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# 用阶段 1 的构建产物覆盖（.dockerignore 已排除宿主机 web/dist）
COPY --from=frontend /web/dist ./web/dist
# 纯 Go 静态编译，去符号表减小体积
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/portkey ./cmd/main.go

# ---- 阶段 3：最小运行镜像 ----
FROM alpine:3.20
# ca-certificates 备 TLS 之需；tini 作 PID 1 处理信号与僵尸进程
RUN apk add --no-cache ca-certificates tini
COPY --from=backend /out/portkey /usr/local/bin/portkey
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh
# 所有状态（portkey.toml + data/）落在 /data，单卷持久化
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8123
ENTRYPOINT ["/sbin/tini", "--", "/usr/local/bin/docker-entrypoint.sh"]
