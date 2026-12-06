# 构建上下文为 FISCO BCOS 源码目录，二进制仍由项目自己的构建流程生成。
FROM security-runtime:network_runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends libstdc++6 libssl3 zlib1g \
    && rm -rf /var/lib/apt/lists/*
COPY build/fisco-bcos-air/fisco-bcos /usr/local/bin/fisco-bcos
COPY tools/.ci/resources/daemons /etc/frr/daemons
