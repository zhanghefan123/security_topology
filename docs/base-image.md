# 镜像组织与构建

## 入口

在 `security_topology` 根目录运行 `bash images/build.sh IMAGE`。支持 `lir_node`、`chainmaker`、`malicious_node`、`realtime_position`、`fabric-peer`、`fabric-orderer`、`fiscoorg/fiscobcos`、`etcd_service`；`all_images` 构建全部。需要 Bash 4+ 和支持缓存挂载、阶段只读挂载及 `--build-context` 的 Docker BuildKit/Buildx。

后端 CLI 的 `images -i IMAGE -o build/rebuild` 调用同一脚本，从 YAML 读取源码目录。两种操作均复用缓存、重新评估构建依赖并更新标签，不预先删除镜像。`remove` 只删除指定业务镜像的已存在标签，不清理内部运行目标或全局缓存。已有容器不会自动更新。

```bash
bash images/build.sh chainmaker
bash images/build.sh fabric-peer --fabric-context /path/to/fabric
bash images/build.sh chainmaker --chainmaker-context /path/to/chainmaker-go-new
bash images/build.sh fiscoorg/fiscobcos --fisco-context /path/to/fisco-bcos
```

默认源码为同级 `chainmaker-go-new`、`fabric`、`fisco-bcos`。ChainMaker 上下文必须同时包含 `chainmaker-go` 和 `zeusnet`。Fabric 上下文必须包含 `fabric-protos/bindings/go-apiv2`；同目录下的 `fabric-samples` 不进入节点镜像构建上下文。目录组织见 [Fabric 工作区](fabric-workspace.md)。FISCO BCOS 保持预编译方式，要求 `build/fisco-bcos-air/fisco-bcos` 已存在。`all_images` 会在构建前检查所有外部源码路径。

## 公共内部目标

`images/runtime/Dockerfile` 维护 Ubuntu 22.04 的公共阶段：

| 目标 | 内容 | 使用方 |
| --- | --- | --- |
| `base` | 证书、时区和软件源 | 自定义构建/运行阶段 |
| `python_build` | Python 3.8.0、开发头文件、C 编译工具 | 构建 wheel、攻击程序；不作业务运行镜像父层 |
| `python_runtime` | Python 安装产物和必要动态库 | 位置服务 |
| `network_runtime` | FRR 9.1 系列、ip/tc、iptables、ping、进程与网络诊断工具 | Fabric、FISCO BCOS |
| `python_network_runtime` | Python 运行层及上述网络能力 | LiR、攻击节点 |

脚本按需生成 `security-runtime:目标名` 内部标签，同次调用每个目标只构建一次。两个网络目标共用 `install-network.sh` 包清单；位置服务不携带 FRR。运行层不安装 GCC、make、CMake、Go、Git 或开发头文件。应用 Python 位于 `/usr/local`，保留 `/usr/bin/python3` 给系统/FRR 使用。

公共基础层先用 Ubuntu 默认源安装 CA 证书和时区包，随后将 Ubuntu APT 源切换为清华 HTTPS 镜像 `https://mirrors.tuna.tsinghua.edu.cn/ubuntu/`，供后续构建/运行阶段安装系统依赖。保留 APT 签名和 TLS 校验。此配置位于 `images/runtime/Dockerfile`；pip 工具安装命令及构建、运行阶段的 `PIP_INDEX_URL` 均使用清华源 `https://pypi.tuna.tsinghua.edu.cn/simple/`，Python 源码下载地址独立设置。需将文件同步到实际构建主机后重建业务镜像，无需因此重编译 Go 后端。

Python 源码从南京大学镜像下载，版本及 SHA-256 固定。构建工具固定为支持 Python 3.8 的 pip 25.0.1、setuptools 75.3.2、wheel 0.45.1。Python 头文件、静态库和标准库测试目录不复制到运行目标。业务依赖先生成 wheel，再只读挂载到安装步骤；wheel 包本身不留在最终层。

## 业务镜像

- `lir_node`：统一服务 Router、卫星、地面站，协议和入口不变。
- `chainmaker`：内部构建阶段下载并校验 Go 1.18.10，最终继承 `lir_node`，只复制 ChainMaker、Wasmer 和 wxdec。
- `malicious_node`：独立构建 libtins/C++ 攻击程序，最终只增加共享库和程序。libtins 子模块保留原路径 `images/ubuntu_with_software/libtins`，以命名上下文只读挂载到构建阶段；该目录不再定义基础镜像。
- `realtime_position`：纯 Python 运行环境，无 FRR 和攻击库。
- Fabric：定义集中于 `images/fabric`，共用 Go 1.23.2 构建阶段，Go 安装包默认从阿里云镜像下载，保留固定 SHA-256 校验，可通过 `FABRIC_GO_SOURCE_URL` 覆盖地址。输出 peer/orderer，保留 latest、3.0.0、3.0 标签和 CCAAS 辅助程序。源码仍位于 Fabric 仓库，构建阶段不执行 CCAAS 测试。
- FISCO BCOS：定义位于 `images/fisco_bcos`，使用与源码基线一致的 v3.15.5 标签；上下文只传入预编译二进制及 FRR 配置，二进制的额外动态依赖需在实际环境核对。
- etcd：`etcd_service` 是命令名，实际拉取 `quay.io/coreos/etcd:v3.5.21`，不再构建包装镜像。

ChainMaker 的 `images/chainmaker/build.sh [上下文] [标签]`、`make final_image` 保留为统一入口的包装。Fabric `make peer-docker/orderer-docker`、FISCO `scripts/build_image.sh` 也转交统一入口。非同级仓库布局可通过 `SECURITY_IMAGE_BUILD_SCRIPT`（Fabric Makefile 变量/FISCO 环境变量）指定入口；ChainMaker 对应 `CHAINMAKER_IMAGE_BUILD_SCRIPT`。

FISCO 仓库的 `.github/workflows/docker.yml` 仍引用自己的 `tools/.ci/Dockerfile`，因此保留该独立发布 CI 入口及原有依赖；它不参与本系统的统一构建。这次没有调整远程发布流程。ChainMaker 的其他上游开发/备份 Dockerfile 同样不属于本地业务镜像入口。

## 配置与迁移

支持环境变量 `PYTHON_SOURCE_URL`、`PYTHON_BUILD_JOBS`（默认 4）、`CHAINMAKER_GO_SOURCE_URL`、`FABRIC_GO_SOURCE_URL`。下载内容必须匹配固定版本和摘要，覆盖地址不会绕过校验。保留原有 amd64 工具链及原生二进制目标，没有新增跨架构支持。

`ubuntu_with_software`、`python_env`、`go_env` 不再是手工构建项。旧 `normal_node`、`consensus_node`、Entrance 创建入口已移除；含这些节点的旧拓扑会被明确拒绝，需要手动更新为现有节点类型。共享 Go `NormalNode` 基础结构及区块链 CPU/内存配置保留。

YAML `container_images.etcd_service` 更新为上述官方镜像地址，其他业务镜像名不变。旧镜像、运行容器和缓存不会自动删除。公共层改动后应重新构建对应业务镜像，并按需重新创建拓扑。

## 验证边界

本次仅做源码、语法、格式、入口/上下文及依赖关系的静态检查，未构建、运行测试或启动容器，也未测量镜像大小。构建阶段和缓存仍占宿主机磁盘，业务镜像瘦身不等于所有缓存一起缩小；共享层不能按镜像列表大小简单累加。
