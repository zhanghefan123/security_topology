FROM security-runtime:python_build AS attack_builder
RUN apt-get update \
    && apt-get install -y --no-install-recommends cmake libpcap-dev \
    && rm -rf /var/lib/apt/lists/*
RUN --mount=type=bind,from=libtins_source,target=/src/libtins \
    cmake -S /src/libtins -B /build/libtins \
        -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=/usr/local \
        -DLIBTINS_ENABLE_CXX11=ON -DLIBTINS_BUILD_SHARED=ON \
        -DLIBTINS_BUILD_EXAMPLES=OFF -DLIBTINS_BUILD_TESTS=OFF \
    && cmake --build /build/libtins && cmake --install /build/libtins --strip \
    && ldconfig

# 修改 Python 服务时可复用 C++ 编译层。
COPY malicious_node/modules/attacks/connection_exhausted_attack/ /src/connection_exhausted_attack/
RUN cmake -S /src/connection_exhausted_attack -B /build/connection_exhausted_attack \
        -DCMAKE_BUILD_TYPE=Release \
    && cmake --build /build/connection_exhausted_attack

COPY malicious_node/ /app/malicious_node/
# 保留包装器使用的可执行文件路径，最终应用目录不携带 C++ 源码及中间文件。
RUN rm -rf /app/malicious_node/modules/attacks/connection_exhausted_attack \
    && install -D -s /build/connection_exhausted_attack/connection_exhausted_attack \
        /app/malicious_node/modules/attacks/connection_exhausted_attack/build/connection_exhausted_attack

FROM security-runtime:python_build AS wheels

COPY resources/requirements.txt /malicious_node/requirements.txt
RUN python -m pip wheel --no-cache-dir --wheel-dir=/wheels -r /malicious_node/requirements.txt

FROM security-runtime:python_network_runtime AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends libpcap0.8 libstdc++6 \
    && rm -rf /var/lib/apt/lists/*
RUN --mount=type=bind,from=wheels,source=/wheels,target=/wheels \
    python -m pip install --no-cache-dir --no-index /wheels/*.whl
COPY --from=attack_builder /usr/local/lib/libtins.so* /usr/local/lib/
RUN ldconfig

COPY resources/daemons /etc/frr/daemons
COPY --from=attack_builder /app/malicious_node/ /malicious_node/

ENTRYPOINT ["python", "/malicious_node/start.py"]
