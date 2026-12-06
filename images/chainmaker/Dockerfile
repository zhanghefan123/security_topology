# Go 工具链仅存在于构建阶段，运行复用 lir_node 的统一网络环境。
# 需先构建当前版本的 lir_node；不在 ChainMaker 中复制第二套网络实现。
#
# 构建上下文仍为同时包含 chainmaker-go 与 zeusnet 的目录，不是本文件目录。
# 推荐入口：bash build.sh /path/to/chainmaker-go-new
FROM security-runtime:base AS builder
RUN apt-get update \
    && apt-get install -y --no-install-recommends build-essential git curl pkg-config \
    && rm -rf /var/lib/apt/lists/*

ARG GO_SOURCE_URL=https://mirrors.nju.edu.cn/golang/go1.18.10.linux-amd64.tar.gz
# 下载独立成层；TLS 中途断开也重试，使用 -o 使重试时清除不完整文件。
RUN curl -fSL --retry 5 --retry-all-errors --retry-delay 3 \
        --connect-timeout 30 --max-time 600 --retry-max-time 1800 \
        "$GO_SOURCE_URL" -o /tmp/go.tgz \
    && echo '5e05400e4c79ef5394424c0eff5b9141cb782da25f64f79d54c98af0a37f8d49  /tmp/go.tgz' | sha256sum -c - \
    && tar -xzf /tmp/go.tgz -C /usr/local && rm /tmp/go.tgz
ENV PATH="/usr/local/go/bin:/go/bin:${PATH}"
ENV GOPATH=/go

ENV GOPROXY=https://goproxy.cn,direct
ENV GOPRIVATE=chainmaker.org

COPY chainmaker-go /chainmaker-go
COPY zeusnet /zeusnet

WORKDIR /chainmaker-go

# 下载依赖（module cache 通过 BuildKit 持久化，避免每次重新拉取）
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod tidy && go mod download
#RUN --mount=type=cache,target=/go/pkg/mod \
#    go mod download

# 编译 chainmaker（module cache + build cache 持久化）
RUN mkdir -p /chainmaker-go/bin
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd main && go build -o ../bin/chainmaker

# 只复制运行产物；网络依赖和 FRR 配置由 lir_node 提供。
FROM lir_node:latest AS runtime
COPY --from=builder /chainmaker-go/bin/chainmaker /chainmaker-go/bin/chainmaker
COPY --from=builder /chainmaker-go/main/libwasmer_runtime_c_api.so /usr/lib/libwasmer.so
COPY --from=builder /chainmaker-go/main/prebuilt/linux/wxdec /usr/bin/wxdec
RUN chmod 755 /usr/bin/wxdec && mkdir -p /chainmaker-go/log /chainmaker-go/data \
    && ldconfig

WORKDIR /chainmaker-go/bin
ENTRYPOINT ["python", "/lir_node/chainmaker_start.py"]
