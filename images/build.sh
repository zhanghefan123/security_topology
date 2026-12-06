#!/usr/bin/env bash
set -euo pipefail
export DOCKER_BUILDKIT=1

# 统一入口按依赖构建；内部运行目标无需用户手动管理。
images_dir="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
workspace_dir="$(CDPATH= cd -- "$images_dir/../.." && pwd)"
image_name="${1:-}"
if [[ $# -gt 0 ]]; then shift; fi
chainmaker_context="$workspace_dir/chainmaker-go-new"
fabric_context="$workspace_dir/fabric"
fisco_context="$workspace_dir/fisco-bcos"
chainmaker_tag=chainmaker:latest
while [[ $# -gt 0 ]]; do
    if [[ $# -lt 2 ]]; then echo "Missing value for $1" >&2; exit 2; fi
    case "$1" in
        --chainmaker-context) chainmaker_context="$2" ;;
        --fabric-context) fabric_context="$2" ;;
        --fisco-context) fisco_context="$2" ;;
        --chainmaker-tag) chainmaker_tag="$2" ;;
        *) echo "Unknown option: $1" >&2; exit 2 ;;
    esac
    shift 2
done
case "$image_name" in
    lir_node|chainmaker|malicious_node|realtime_position|fabric-peer|fabric-orderer|fiscoorg/fiscobcos|etcd_service|all_images) ;;
    *) echo 'Usage: bash images/build.sh IMAGE [--chainmaker-context DIR] [--fabric-context DIR] [--fisco-context DIR]. Images: lir_node, chainmaker, malicious_node, realtime_position, fabric-peer, fabric-orderer, fiscoorg/fiscobcos, etcd_service, all_images' >&2; exit 2 ;;
esac
require_file() {
    if [[ ! -f "$1" ]]; then echo "Required source file missing: $1" >&2; exit 2; fi
}
# 先检查外部源码路径，避免构建中途才发现上下文选错。
if [[ "$image_name" == chainmaker || "$image_name" == all_images ]]; then
    require_file "$chainmaker_context/chainmaker-go/go.mod"
    require_file "$chainmaker_context/zeusnet/go.mod"
fi
if [[ "$image_name" == fabric-* || "$image_name" == all_images ]]; then
    require_file "$fabric_context/go.mod"
    require_file "$fabric_context/ccaas_builder/go.mod"
    require_file "$fabric_context/fabric-protos/bindings/go-apiv2/go.mod"
fi
if [[ "$image_name" == fiscoorg/fiscobcos || "$image_name" == all_images ]]; then
    require_file "$fisco_context/build/fisco-bcos-air/fisco-bcos"
fi
if [[ "$image_name" == malicious_node || "$image_name" == all_images ]]; then
    require_file "$images_dir/ubuntu_with_software/libtins/CMakeLists.txt"
fi

declare -A built=()
build_runtime() {
    local target="$1"
    if [[ "${built[runtime_$target]:-}" == 1 ]]; then return; fi
    local args=(build --target "$target" -t "security-runtime:$target" -f "$images_dir/runtime/Dockerfile")
    if [[ -n "${PYTHON_SOURCE_URL:-}" ]]; then args+=(--build-arg "PYTHON_SOURCE_URL=$PYTHON_SOURCE_URL"); fi
    if [[ -n "${PYTHON_BUILD_JOBS:-}" ]]; then args+=(--build-arg "PYTHON_BUILD_JOBS=$PYTHON_BUILD_JOBS"); fi
    docker "${args[@]}" "$images_dir/runtime"
    built[runtime_$target]=1
}
build_image() {
    local name="$1"
    if [[ "${built[$name]:-}" == 1 ]]; then return; fi
    case "$name" in
        etcd_service)
            docker pull quay.io/coreos/etcd:v3.5.21
            ;;
        lir_node|malicious_node|realtime_position)
            build_runtime python_build
            if [[ "$name" == realtime_position ]]; then build_runtime python_runtime; else build_runtime python_network_runtime; fi
            local args=(build -t "$name:latest" -f "$images_dir/$name/Dockerfile")
            if [[ "$name" == malicious_node ]]; then
                args+=(--build-context "libtins_source=$images_dir/ubuntu_with_software/libtins")
            fi
            docker "${args[@]}" "$images_dir/$name"
            ;;
        chainmaker)
            build_runtime base
            build_image lir_node
            local args=(build -t "$chainmaker_tag" -f "$images_dir/chainmaker/Dockerfile")
            if [[ -n "${CHAINMAKER_GO_SOURCE_URL:-}" ]]; then args+=(--build-arg "GO_SOURCE_URL=$CHAINMAKER_GO_SOURCE_URL"); fi
            docker "${args[@]}" "$chainmaker_context"
            ;;
        fabric-peer|fabric-orderer)
            build_runtime base
            build_runtime network_runtime
            local target="${name#fabric-}"
            local commit
            commit="$(git -C "$fabric_context" rev-parse --short HEAD 2>/dev/null || echo local)"
            local args=(build --target "$target" --build-arg "FABRIC_COMMIT=$commit"
                -t "hyperledger/$name:latest" -t "hyperledger/$name:3.0.0" -t "hyperledger/$name:3.0"
                -f "$images_dir/fabric/Dockerfile")
            if [[ -n "${FABRIC_GO_SOURCE_URL:-}" ]]; then args+=(--build-arg "GO_SOURCE_URL=$FABRIC_GO_SOURCE_URL"); fi
            docker "${args[@]}" "$fabric_context"
            ;;
        fiscoorg/fiscobcos)
            build_runtime network_runtime
            docker build -t fiscoorg/fiscobcos:v3.15.5 -f "$images_dir/fisco_bcos/Dockerfile" "$fisco_context"
            ;;
    esac
    built[$name]=1
}
if [[ "$image_name" == all_images ]]; then
    for name in etcd_service lir_node chainmaker malicious_node realtime_position fabric-peer fabric-orderer fiscoorg/fiscobcos; do
        build_image "$name"
    done
else
    build_image "$image_name"
fi
