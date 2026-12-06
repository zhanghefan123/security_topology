# FISCO BCOS 原生核心与拓扑适配

## 源码基线

FISCO-BCOS 工作树的核心模块恢复到本地 `v3.15.5` 标签：
`2f881f43bfef7410812702bf6f63b4fa3fe506e6`。

恢复范围包括 `bcos-*`、`libinitializer`、`lightnode` 中的原有改动：PBFT、视图切换、消息协议、同步队列、封块、交易池、网络回调及配套接口。旧的 MessageStruct 和手工放入源码树的 Protobuf 生成文件已移入备份，后续由官方 CMake 根据恢复后的 `.proto` 生成。

核心不再链接 `zeusnet`。只有 Air 可执行文件的 CMake 和 `main.cpp` 保留接入点；`zeusnet` 负责启动 FRR、采集操作系统 TCP 连接数量并写入 etcd，不参与共识与同步决策。未设置 `CONTAINER_NAME` 时不启动拓扑适配。未配置 etcd 地址时跳过 TCP 上报。原实验 HTTP 服务已移除。

保留平台的挂载、网络命名空间、RPC 端口映射、证书与配置生成、SDK 压测和镜像打包。旧 CI Dockerfile、归档工具 Cargo.lock 等不属于本次核心恢复范围，仓库整体并非完全无差异的上游副本。

## 配置入口

拓扑运行目录已迁入 `fisco-bcos/examples/topology`，由 `paths.fisco_bcos_example_dir` 指定。默认配置保留原 Linux 部署根目录 `/home/zhf/Projects/emulator`；若后端运行在当前 Windows 工作区对应的 WSL 中，应填写 `/mnt/c/Users/zhf/Desktop/analysis/fisco-bcos/examples/topology`。路径必须能被后端及 Docker 宿主机访问。

启动拓扑时，后端从 `security_topology/resources/FISCO_BCOS_EXAMPLE/build_chain.sh` 复制模板到该目录，替换参数后生成 `nodes/`。节点目录仍挂载到容器 `/data`，SDK 仍从 `nodes/127.0.0.1/sdk/` 读取证书；销毁拓扑只删除运行目录内的 `nodes/`。

`build_chain.sh` 是生成的工作副本，修改模板应在后端 resources 中完成。该工作副本及含证书、私钥和链数据的 `nodes/` 不纳入 Git。保留的 `start.sh`、`start_docker.sh` 是手动生成四节点配置的快捷入口，可从任意工作目录通过 Bash 调用；它们不负责平台拓扑接入，平台运行仍应使用后端或 security_ui。

已有容器的宿主机挂载路径不会随目录移动更新。部署这次目录变更前，应先停止并移除使用旧目录的拓扑，再以新配置创建；迁移本身不会操作容器。

在后端 `resources/configuration.yml` 的 `blockchain.fisco_bcos` 中配置：

| YAML 参数 | 官方配置文件及字段 | 当前默认值 |
| --- | --- | --- |
| `leader_period` | `config.genesis` → `consensus.leader_period` | 1 |
| `block_transaction_count_limit` | `config.genesis` → `consensus.block_tx_count_limit` | 100 |
| `minimum_seal_time` | `config.ini` → `consensus.min_seal_time` | 100 ms |
| `checkpoint_timeout` | `config.ini` → `consensus.checkpoint_timeout` | 5000 ms |
| `pipeline_size` | `config.ini` → `consensus.pipeline_size` | 50 |
| `log_level` | `config.ini` → `log.level` | error |

这些是平台默认值，不表示全部采用上游默认值。配置生成前校验官方限制：最小封块时间 1～600000 ms、检查点超时至少 3000 ms、pipeline 至少 50。

旧的 `consensus_timeout` 是定制实现的参数，不能直接等同于官方 `checkpoint_timeout`。`watermark_limit` 及黑名单、快速/递归切换、pending、修改版区块请求、同步线程/分片/TTL 等定制参数已移除；请同步更新个人 YAML 和实验 Overrides。严格配置解析会拒绝旧字段。

`chain_simulation run-consortium-chain fiscobcos` 保留时间线、重复次数、压测线程和网络攻击参数，移除原先依赖定制核心的开关。ChainMaker 的相关开关不受影响。

## 监控变化

保留接口流量、CPU、内存、TCP 连接和客户端交易统计。原核心插桩提供的区块高度、超时、消息数量、黑名单及下载队列统计不再采集；相关历史序列保持为空，不补零，不生成这些 FISCO 实验结果文件。以后如需区块高度，可另接官方 RPC，不需要修改共识核心。

## 备份与后续构建

本次操作前的备份位于工作区 `.backup/fisco-v3.15.5-restore-20261115-204029/`：

- `before.zip`：可读取的原文件、暂存区/工作区补丁与基线差异。
- `supplement.zip`：补充保存的实验 CLI 原文件。
- `preserved-files/`：从活动源码中移出的旧文件，包括受读取权限限制的 Protobuf 文件和 HTTP 头文件。
- `manifest.json`、`restoration.json`：原文件摘要、初始读取限制及恢复/移出清单。

没有修改 Git 暂存区，也没有启动容器、编译或运行测试。源码恢复不会更新已经存在的二进制或镜像。

后续在 Linux 上重新构建时，应使用干净的构建目录重新生成 Protobuf，避免复用旧消息布局的生成文件和对象文件。镜像打包仍读取 `fisco-bcos/build/fisco-bcos-air/fisco-bcos`；确认它来自本次源码构建后，再执行 `./cmd images -i fiscoorg/fiscobcos -o build`。镜像、默认配置和构建脚本的版本标签已统一为 `v3.15.5`。新旧定制协议节点不应混合组成同一实验网络，应重新创建拓扑及节点配置。

项目目录现统一为小写 `fisco-bcos/`。CLion 应重新打开此目录；若曾在大写路径下配置过 CMake，请使用 Reset Cache and Reload Project 重新生成本机构建配置。旧的依赖和编译产物仍保留，本次更名没有运行 CMake。
