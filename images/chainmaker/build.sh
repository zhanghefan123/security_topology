#!/usr/bin/env bash
set -euo pipefail
# 保留 Makefile 兼容入口，依赖解析统一交给 images/build.sh。
script_dir="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
if (( $# > 2 )); then
    echo 'Usage: bash build.sh [source_context] [image_tag]' >&2
    exit 2
fi
exec bash "$script_dir/../build.sh" chainmaker --chainmaker-context "${1:-$script_dir/../../../chainmaker-go-new}" --chainmaker-tag "${2:-chainmaker:latest}"
