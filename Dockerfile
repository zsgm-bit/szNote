# ---- 构建阶段：编译 Go 单二进制（纯标准库，无需联网拉依赖）----
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
COPY static ./static
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.appVersion=${VERSION}" -o /sznote .

# ---- 运行阶段：极小镜像 ----
FROM alpine:3.20
LABEL org.opencontainers.image.title="szNote" \
      org.opencontainers.image.description="自托管网页笔记服务（Apache License 2.0）" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.url="https://github.com/zsgm-bit/szNote"
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /sznote /app/sznote
# 许可文本随镜像分发（Apache-2.0 要求保留版权、许可与 NOTICE 声明）；源码见 https://github.com/zsgm-bit/szNote
COPY LICENSE NOTICE THIRD_PARTY_NOTICES.md README.md /app/
# 内置一份发布默认配置（fail-closed：未设密码时拒绝启动）；
# 实际部署用 volume 挂载覆盖（见 docker-compose.yml），改配置不用重建镜像
COPY config.default.json /app/config.json
# 配置模板（字段说明齐全），改配置时可参照
COPY config.example.json /app/config.example.json
VOLUME /app/data
EXPOSE 9720
ENTRYPOINT ["/app/sznote"]
