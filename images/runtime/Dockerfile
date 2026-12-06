# syntax=docker/dockerfile:1
FROM ubuntu:22.04 AS base
ENV TZ=Asia/Shanghai
# 先用 Ubuntu 默认源安装 CA，再切换到清华 HTTPS 源供后续阶段使用。
RUN ln -snf /usr/share/zoneinfo/$TZ /etc/localtime && echo "$TZ" > /etc/timezone \
    && apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates tzdata \
    && sed -i 's|http://archive.ubuntu.com/ubuntu/|https://mirrors.tuna.tsinghua.edu.cn/ubuntu/|g; s|http://security.ubuntu.com/ubuntu/|https://mirrors.tuna.tsinghua.edu.cn/ubuntu/|g' /etc/apt/sources.list \
    && rm -rf /var/lib/apt/lists/*

# 编译工具只存在于内部构建目标；所有业务运行目标均从 base 派生。
FROM base AS python_build
ARG PYTHON_SOURCE_URL=https://mirror.nju.edu.cn/python/3.8.0/Python-3.8.0.tgz
ARG PYTHON_BUILD_JOBS=4
RUN apt-get update \
    && apt-get install -y --no-install-recommends build-essential curl pkg-config \
        libbz2-dev libffi-dev libgdbm-dev libncurses5-dev libreadline-dev libsqlite3-dev libssl-dev zlib1g-dev \
    && rm -rf /var/lib/apt/lists/* \
    && curl -fSL --retry 3 "$PYTHON_SOURCE_URL" -o /tmp/Python.tgz \
    && echo 'f1069ad3cae8e7ec467aa98a6565a62a48ef196cb8f1455a245a08db5e1792df  /tmp/Python.tgz' | sha256sum -c - \
    && test "$PYTHON_BUILD_JOBS" -gt 0 \
    && mkdir /src && tar -xzf /tmp/Python.tgz -C /src \
    && cd /src/Python-3.8.0 && ./configure --prefix=/usr/local \
    && make -j"$PYTHON_BUILD_JOBS" && make install \
    && ln -s python3 /usr/local/bin/python && ln -s pip3 /usr/local/bin/pip \
    && python -m pip install --no-cache-dir -i https://pypi.tuna.tsinghua.edu.cn/simple/ 'pip==25.0.1' 'setuptools==75.3.2' 'wheel==0.45.1' \
    && mkdir /opt/python-runtime && cp -a /usr/local/. /opt/python-runtime/ \
    && rm -rf /opt/python-runtime/include /opt/python-runtime/lib/python3.8/test \
    && find /opt/python-runtime -name '*.a' -delete \
    && rm -rf /src /tmp/Python.tgz
ENV PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple/

FROM base AS python_runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends libbz2-1.0 libffi8 libgdbm6 libgdbm-compat4 \
        libncursesw6 libreadline8 libsqlite3-0 libssl3 zlib1g \
    && rm -rf /var/lib/apt/lists/*
COPY --from=python_build /opt/python-runtime/ /usr/local/
# 保留应用使用的 python 命令，不替换 FRR/系统脚本使用的 /usr/bin/python3。
RUN ln -s /usr/local/bin/python3 /usr/bin/python && ln -s /usr/local/bin/pip3 /usr/bin/pip
ENV PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple/

FROM base AS network_runtime
COPY install-network.sh /tmp/install-network.sh
RUN sh /tmp/install-network.sh && rm /tmp/install-network.sh

FROM python_runtime AS python_network_runtime
COPY install-network.sh /tmp/install-network.sh
RUN sh /tmp/install-network.sh && rm /tmp/install-network.sh
