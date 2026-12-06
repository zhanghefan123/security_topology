# syntax=docker/dockerfile:1
# 构建上下文为 Fabric 源码目录；两个运行目标共享同一构建层。
FROM security-runtime:base AS builder
ARG GO_SOURCE_URL=https://mirrors.aliyun.com/golang/go1.23.2.linux-amd64.tar.gz
ARG FABRIC_COMMIT=local
RUN apt-get update \
    && apt-get install -y --no-install-recommends build-essential git curl pkg-config \
    && rm -rf /var/lib/apt/lists/* \
    && curl -fSL --retry 3 "$GO_SOURCE_URL" -o /tmp/go.tgz \
    && echo '542d3c1705f1c6a1c5a80d5dc62e2e45171af291e755d591c5e6531ef63b454e  /tmp/go.tgz' | sha256sum -c - \
    && tar -xzf /tmp/go.tgz -C /usr/local && rm /tmp/go.tgz
ENV PATH="/usr/local/go/bin:/go/bin:${PATH}" GOPATH=/go GOPROXY=https://mirrors.aliyun.com/goproxy/
WORKDIR /src/fabric
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    make peer orderer GO_TAGS="" FABRIC_VER=3.0.0 EXTRA_VERSION="$FABRIC_COMMIT" \
    && cd ccaas_builder \
    && go build -buildvcs=false -o /out/ccaas/detect ./cmd/detect/ \
    && go build -buildvcs=false -o /out/ccaas/build ./cmd/build/ \
    && go build -buildvcs=false -o /out/ccaas/release ./cmd/release/

FROM security-runtime:network_runtime AS runtime
ENV FABRIC_CFG_PATH=/etc/hyperledger/fabric FABRIC_VER=3.0.0
RUN echo 'hosts: files dns' > /etc/nsswitch.conf
COPY --from=builder /src/fabric/sampleconfig/msp /etc/hyperledger/fabric/msp

FROM runtime AS peer
COPY --from=builder /src/fabric/build/bin/peer /usr/local/bin/peer
COPY --from=builder /src/fabric/sampleconfig/core.yaml /etc/hyperledger/fabric/core.yaml
COPY --from=builder /out/ccaas/ /opt/hyperledger/ccaas_builder/bin/
COPY images/peer/resources/daemons /etc/frr/daemons
VOLUME ["/etc/hyperledger/fabric", "/var/hyperledger"]
EXPOSE 7051
CMD ["peer", "node", "start"]

FROM runtime AS orderer
COPY --from=builder /src/fabric/build/bin/orderer /usr/local/bin/orderer
COPY --from=builder /src/fabric/sampleconfig/orderer.yaml /etc/hyperledger/fabric/orderer.yaml
COPY --from=builder /src/fabric/sampleconfig/configtx.yaml /etc/hyperledger/fabric/configtx.yaml
COPY images/orderer/resources/daemons /etc/frr/daemons
VOLUME ["/etc/hyperledger/fabric", "/var/hyperledger"]
EXPOSE 7050
CMD ["orderer", "start"]
