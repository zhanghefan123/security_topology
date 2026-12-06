#!/bin/sh
set -eu
# 两个运行目标共享同一份网络软件清单，避免 Python 服务强制继承 FRR。
apt-get update
apt-get install -y --no-install-recommends curl
curl -fsSL --retry 3 https://deb.frrouting.org/frr/keys.gpg -o /usr/share/keyrings/frrouting.gpg
echo 'deb [signed-by=/usr/share/keyrings/frrouting.gpg] https://deb.frrouting.org/frr jammy frr-9.1' > /etc/apt/sources.list.d/frr.list
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold" \
    frr frr-pythontools iproute2 iptables iputils-ping net-tools procps tcpdump
apt-get purge -y curl
apt-get clean
rm -rf /var/lib/apt/lists/*
