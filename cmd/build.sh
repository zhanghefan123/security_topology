#!/usr/bin/env bash
set -euo pipefail

# 固定在脚本目录构建；运行数据由 sudo 创建时，先补齐所有用户的读取/遍历权限。
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
project_dir="$(cd -- "$script_dir/.." && pwd -P)"
cd -- "$script_dir"

repair_runtime_access() {
    local directory="$1"
    if [[ -L "$directory" ]]; then
        printf '拒绝递归修改符号链接目录：%s\n' "$directory" >&2
        return 1
    fi
    [[ -d "$directory" ]] || return 0
    # -P 不跟随内部符号链接；仅补齐访问权限，不扩大写权限或修改所有者。
    if ! find -P "$directory" -type d ! -perm -0555 -exec chmod a+rx -- {} + -o -type f ! -perm -0444 -exec chmod a+r -- {} + 2>/dev/null; then
        printf '修复 root 创建的运行目录，需要 sudo：%s\n' "$directory"
        sudo find -P "$directory" -type d ! -perm -0555 -exec chmod a+rx -- {} + -o -type f ! -perm -0444 -exec chmod a+r -- {} +
    fi
}

repair_runtime_access "$project_dir/logs"
if [[ -L "$project_dir/simulation" ]]; then
    printf '拒绝修改符号链接 simulation 目录\n' >&2
    exit 1
fi
if [[ -d "$project_dir/simulation" ]]; then
    if ! find -P "$project_dir/simulation" -maxdepth 0 -type d ! -perm -0555 -exec chmod a+rx -- {} + 2>/dev/null; then
        sudo chmod a+rx -- "$project_dir/simulation"
    fi
fi
repair_runtime_access "$project_dir/simulation/chainmaker"

go mod tidy
# FISCO BCOS API 的动态库搜索路径。
go build -ldflags="-r /usr/local/lib"
