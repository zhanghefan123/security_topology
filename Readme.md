# 1. security_topology

- 功能：生成拓扑供共识协议进行测试

- 三种链的 SDK 压测流程、参数、指标及超时边界见 [统一区块链交易压测](docs/blockchain-tps.md)。

- FISCO BCOS 的源码基线、参数迁移、监控变化和重新构建说明见 [原生核心与拓扑适配](docs/fisco-upstream-core.md)。

## ChainMaker 实验目录

相关实现集中在 `modules/chain_prepares/` 下：

- `chainmaker_prepare/chainmaker_prepare.go` 定义准备对象，`generate.go` 编排并执行证书、节点和创世配置生成。
- `chainmaker_prepare/sdk.go` 只负责生成 SDK 配置；`validate.go` 负责生成结果的校验。
- `chainmaker_runtime/run.go` 管理本次实验的目录、路径、生成状态和配置摘要，供准备流程、容器和 SDK 共用。

两个目录是相邻的独立 Go 包；`chainmaker_runtime` 不依赖项目的全局配置或拓扑实体，避免循环引用。

ChainMaker 的运行产物统一由 `paths.generated_configs_dir` 管理（默认 `../simulation`，相对于后端工作目录解析）。每次新建拓扑都会创建独立目录：

```text
simulation/
├── ChainMakerNode-1/                 # 既有的接口、路由和 Peer ID 映射等网络配置
└── chainmaker/runs/<run-id>/
    ├── manifest.json                # 实验 ID、生成状态、共识类型、Peer ID、配置 SHA-256
    ├── generated/                   # cryptogen 输入、PKCS11 配置和 bc 模板
    ├── crypto-config/               # 本次实验生成的证书和私钥
    ├── sdk/sdk_config.yml           # 本次实验的 SDK 配置
    └── nodes/ChainMakerNode-1/       # 其他节点同结构
        ├── config/                 # chainmaker.yml、log.yml、chainconfig/bc1.yml、certs/
        ├── data/                   # 数据库等持久化数据
        └── log/                    # 节点日志
```

- 新建拓扑使用新证书和空数据库；直接重启已有容器仍使用该容器原来的挂载目录。销毁再创建属于新实验，不自动恢复旧数据库。
- 配置生成结束前校验 YAML、共识节点身份及所需证书；失败的实验标记为 `failed`，完整生成后才标记为 `ready`。`generation_status` 仅表示配置生成状态，不表示节点已经成功启动。
- 容器挂载和 SDK 管理员签名都读取当前实验；SDK RPC 地址按实际端口生成。启动前以及创建 SDK 客户端前检查配置摘要，防止配置/身份文件在生成后被意外替换。
- 后端启动日志会输出实验目录；也可以通过容器标签查看，例如 `docker inspect --format '{{ index .Config.Labels "security_topology.chainmaker.run_dir" }}' ChainMakerNode-1`。
- 销毁拓扑会保留整个 ChainMaker 实验目录。普通网络配置仅在对应容器移除后清理，并检查是否仍被其他容器挂载；不会再清空整个 `simulation`。
- 历史实验暂由用户显式清理：先移除使用该实验目录的所有容器（停止状态的容器也持有挂载），再按完整路径删除对应的 `chainmaker/runs/<run-id>` 目录。没有新增自动清理或恢复历史实验的接口。
- `blockchain.chainmaker.build_dir` / HTTP `chainmaker_build` 仅兼容旧配置，不再决定输出位置。源码、模板、cryptogen 可执行文件仍由原路径提供，合约 WASM 示例仍是源码内的静态资源。
- 不再向 `cmd/build`、`cmd/crypto-config`、`cmd/testdata/crypto-config`、ChainMaker 源码目录内的 `tools/cmc/testdata` 或 `scripts/docker/multi_node` 写入/复制实验产物；不自动迁移或删除这些位置的历史文件。

## 节点控制台

- 拓扑中的“创建 webshell”打开 `/instance/<节点名>`，自动创建一个终端。刷新节点信息或重载终端不会新增 WebShell；离开页面会请求关闭终端，销毁拓扑也会清理剩余终端。
- Cesium 中右键卫星或地面站使用同一套深色图标菜单。运行中的节点可打开控制台或定位视角；未启动时，地面站菜单可加入或移出星座配置。点击外部、按 Esc 或移动视角会关闭菜单。
- `/getNodeDetails` 和 `/startWebShell` 只接受当前拓扑或星座管理的节点名称，支持卫星和地面站。快照按需读取容器资源、IPv4/IPv6 路由和配置。页面默认手动模式，打开页面或点击“手动刷新”时请求；可开启定时刷新，每次请求完成后间隔 5 秒再请求，点击“停止定时刷新”即可关闭。两种模式都只替换当前快照，不保存历史；刷新不会新建 WebShell。
- ChainMaker 展示 `chainmaker.yml`、`chainconfig/bc1.yml` 和 `log.yml`。CPU 使用率以一个逻辑核心的 100% 为基准；内存使用量扣除 Docker 报告的 inactive file cache。
- ChainMaker 节点不再创建性能历史监控器，不监听和保存其高度、TCP、超时、黑名单等节点指标。旧的节点曲线接口对 ChainMaker 返回 410；拓扑主页的交易测试和 TPS 统计保持原有行为。
- ChainMaker 容器设置 `ENABLE_NODE_TELEMETRY=false`；本地 `chainmaker-go-new/zeusnet` 默认关闭指标上报，不创建监控 etcd 客户端、不写监控键。需要重新构建 ChainMaker 节点镜像并重新创建容器，旧镜像不会因后端更新而自动停止上报。
- 本次调整只停用节点监控数据；链运行所需的证书、配置、数据库和节点日志仍按上述实验目录规则保留。

## 统一 Python 节点运行环境

路由器、卫星和地面站统一使用 YAML `container_images.lir_node` 配置指定的镜像，公共运行层由统一镜像入口自动构建。
后端以 `NODE_ROLE=router|satellite|ground_station` 指定角色，
以 `NODE_CONFIG_PATH` 指定配置。角色与协议能力分开：`enable_path_validation` 控制内核协议初始化，
关闭时直接启动通用 IPv6/SRv6 收发服务；开启时使用既有 LiR 控制服务和路径验证实现。

星座默认使用 IPv6/SRv6；设置 `constellation.lir_enabled: true` 可让卫星和地面站启用 LiR 单播 UDP/TCP，经 pv0 发送，按单位跳数选路并随链路变化更新。其他路径验证协议与 SEC_PATH_MAB 仍用于固网。开启方法、命令和限制见 [星座 LiR 说明](modules/controller/lir/README.md)。
卫星角色不加载路径验证内核配置，星座初始化不生成 LiR 路由；Python 启动入口也拒绝为星座角色启用路径验证。
固网的路径验证和 SEC_PATH_MAB 实现保持原有行为。

这三种角色只需构建统一的 `images/lir_node` 镜像。`images/ground_station`、`images/normal_satellite`、
`images/router` 及其旧 Go 程序已移除，对应的独立镜像构建选项已停用。
后端的 `Router`、`CreateRouter`、地面站实体及轨道、位置和链路管理仍保留。

### 旧配置迁移

- 卫星统一使用 `Satellite` 实体、`CreateSatellite` 入口，新容器名为 `Satellite-N`，地面站仍为 `GroundStation-N`。
- `constellation.satellite.node_type` 推荐使用 `0`；旧值 `13` 会归一化为 `0`，不再代表路径验证卫星。
- 类型名解析接受 `Satellite`、`NormalSatellite`、`LiRSatellite`。为兼容已有协议，protobuf 原有枚举编号和描述符保留，业务层统一使用 Satellite。
- 旧 YAML 镜像字段 `normal_satellite`、`lir_satellite`、`ground_station`、`router` 仍可读取，但不参与这些节点的镜像选择；请将实际镜像标签填入 `container_images.lir_node`（HTTP 字段为 `images_config.lir_node_image_name`）。
- 更新后需停止旧星座并重新创建。脚本、实验端点中的 `NormalSatellite-N` / `LiRSatellite-N` 要改为新容器名；兼容类型读取不等于保留旧容器名称。
- 本次不自动删除已有 Docker 镜像、容器或生成配置目录。

## 星座跨轨链路极区切换

`resources/configuration.yml` 中的配置（纬度单位为度，取南北纬绝对值）：

```yaml
constellation:
  position_updates_enabled: true
  polar_isl:
    enabled: true
    enter_latitude_deg: 70
    exit_latitude_deg: 65
```

跨轨链路任意一端达到 70° 时断开；两端都回到 65° 或以下时恢复原来的邻星连接。
65°～70° 之间保持原状态以避免反复切换。同轨链路保持连接，不自动改连其他邻星。
阈值可调整；`enabled: false` 关闭此功能（需重新启动星座）。启用时后端自动启动位置服务和位置监听；
`position_updates_enabled: false` 仍表示按原有行为停止持续推进位置，不会凭墙钟时间模拟过极。

位置服务通过既有 etcd 数据上报纬度（弧度），后端仅计算更新卫星关联的跨轨链路。
断开/恢复通过 namespace Netlink socket 对两端执行 down/up，保留 veth、接口名和 ifindex；
这里的“重建”是恢复逻辑连接，不是删除重建 veth。恢复时重新设置接口地址及原有 boot/static 路由。
失败的操作每秒重试，不会把尚未恢复成功的链路放回拓扑。日志中的 `polar ISL ... up=false/true`
分别表示断开/恢复成功；Web 位置接口返回的 `isls` 也会相应移除/恢复该链路。

`srv6_routing_mode: controller` 会收到通知，更新严格 End.X 路径并增量下发；
原有 `static` 模式保留，但不因极区断链自动选择替代路径。位置监听启动时读取快照，再从其 revision
继续监听，断线或压缩后重新同步。接口状态变化会使 SRv6 控制器立即刷新该节点的地址与路由缓存。

本功能只改后端，重新构建后端并重新启动星座即可，不需要为此重建卫星或位置服务镜像。

# 2. 注意事项

- 依赖：
- [1] go 1.23.0 ｜ go 1.23.1
- [2] sudo apt-get install build-essential
- [3] 使用的 protoc 版本 v3.20.3 下载方式 wget https://github.com/protocolbuffers/protobuf/releases/download/v3.20.3/protoc-3.20.3-linux-x86_64.zip
- [4] 使用的 protoc-gen-go 版本 v1.23.0 下载方式 go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.23.0
- [5] fabric project 的存放位置被限定在 /home/zhf/Projects/emulator/fabric, 我们的 cmd/images 是通过切换到相应的目录进行创建的

# 3. 各个文件夹的功能
- [1] api
  - [1] chainmaker_api 长安链相应的 api
  - [2] container_api 容器创建/启动/删除相关的 api
  - [3] etcd_api etcd 设置键值对相关的 api
  - [4] linux_tc_api linux tc 设置带宽, 延迟相关的 api
  - [5] multithreading 多线程执行相关的 api
  - [6] route 计算最短路相关的 api
- [2] cmd
  - [1] constellation cobra 星座命令
  - [2] http_service cobra http 服务命令
  - [3] images cobra 镜像处理命令
  - [4] root cobra 主命令
  - [5] test 测试命令 - cobra 测试代码可以放到里面
  - [6] testdata - cobra 长安链相关的测试数据
  - [7] variables - cobra 可供构建的镜像
- [3] configs 配置读取文件夹
- [4] images 存放各个镜像的 Dockerfile 以及相应的依赖
- [5] modules
  -  [1] chainmaker_prepare 长安链 prepare.sh 脚本的 go 语言实现
  -  [2] docker docker 容器客户端创建 api
  -  [3] entities 拓扑之中的各种实体
    - [1] abstract_entities 抽象实体
      - [1] intf 抽象接口
      - [2] link 抽象链路
      - [3] node 抽象节点
    - [2] real_entities 实际实体
      - [1] constellation 星座
      - [2] nodes 各种节点
      - [3] normal_node 各种节点的基础版
      - [4] position_info 位置信息
      - [5] satellites 
      - [6] services 服务
      - [7] topology 拓扑
  -  [4] interface_rate 监控接口速率
  -  [5] logger 日志
  -  [6] utils 相关工具
  -  [7] webshell 前端 shell 创建 api
- [6] resources 存放资源 / 包含配置文件, 长安链依赖
- [7] scripts 脚本文件存放目录，现在仅有删除所有容器和链路的 delete.sh
- [8] services
  - [1] http 代表 http 服务
  - [2] position 代表位置服务
- [9] test 测试目录

# 4. 构建镜像的详细步骤

公共基础镜像的构建阶段、保留依赖及瘦身范围见 [基础镜像说明](docs/base-image.md)。

`./cmd http_service` 的日志级别、轮询降噪和外部任务日志见 [后端日志说明](docs/backend-logging.md)。

统一入口自动准备公共运行层，Python 和 Go 只在构建阶段下载并校验，不再手工构建 `ubuntu_with_software`、`python_env` 或 `go_env`。

- [0] 进入 chainmaker/tools/chainmaker-cryptogen/ 然后执行 make 操作
- [1] 调整 cmd/build.sh 之中的内容, 利用本机的 go 路径进行 build
- [2] 调整 resources/configuration.yml 之中的 chainmaker_go_project_path 以及 crypto_gen_path
- [3] bash build.sh 进行构建
- [7] ./cmd images -i etcd_service -o build
- [8] 将 resources/configuration.yml 之中的 real_time_position_dir 设置为实际的网络项目文件夹的路径
- [9] ./cmd images -i realtime_position -o build
- [10] ./cmd images -i lir_node -o build（卫星、地面站和路由器共用）
- [11] 路由器复用上面的 lir_node 镜像，通过 NODE_ROLE=router 启动，无需单独构建。
- [13] ./cmd images -i malicious_node -o build

也可从项目根目录直接运行 `bash images/build.sh chainmaker`、`bash images/build.sh fabric-peer` 等，无需先编译后端 CLI。完整参数、外部源码目录和迁移说明见上述文档。

# 5. 启动的详细步骤

- [1] 进入 security_topology/cmd
- [2] 执行 bash build.sh 进行 build 操作
- [3] sudo ./cmd http_service 就可以完成 http 服务的启动, 注意一定要执行 sudo

# 6. submodule 相关内容

- [1] 如果要提交 submodule 之中的内容, git add [到子模块的路径]
- [2] git commit

# 7. 想要添加自己节点的完整步骤

- [1] 首先在 images_config.go 以及 configuration.yml 之中添加镜像名称.
- [2] 在 entities.proto 之中添加自己的类型, 并在其目录执行 protoc --go_out=../types entities.proto
- [3] 然后在 Topology.go 之中添加相应的集合 (以 LirNode 为例), 需要添加 LirNodes, LirAbstractNodes
- [4] 在 create_container.go 之中添加对应类型节点的容器创建过程
- [5] 在 abstract_node.go 之中添加从抽象节点之中提取普通节点的过程
- [6] 在 modules/entities/real_entities/nodes 下添加自己的节点类型
- [7] 在 topology_init.go 之中的 GenerateNodes 和 getSourceNodeAndTargetNode 函数之中添加新类型的相应处理逻辑
- [8] 在 modules/entities/types/utils.go 之中添加自己的节点的前缀

# 8. 当部署的位置发生变化的时候需要修改的文件

- [1] 需要修改 cmd/build.sh 之中的 go 语言的绝对路径
- [2] 需要修改 resources/configuration.yml 之中的 chainmaker_go_project_path 和 chainmaker_gen_path

# 9. 在进行 udp 吞吐量的测试的时候需要增大 udp 的接收缓冲区, 否则包可能收不完
- [1] sudo sysctl -w net.core.rmem_max=167772160  # 160 MiB
- [2] sudo sysctl -w net.core.rmem_default=167772160

# 10. fabric 要使用 DNS, 这里确保宿主机监听所有的 IP 地址

修改 /etc/systemd/resolved.conf

```
#  This file is part of systemd.
#
#  systemd is free software; you can redistribute it and/or modify it under the
#  terms of the GNU Lesser General Public License as published by the Free
#  Software Foundation; either version 2.1 of the License, or (at your option)
#  any later version.
#
# Entries in this file show the compile time defaults. Local configuration
# should be created by either modifying this file, or by creating "drop-ins" in
# the resolved.conf.d/ subdirectory. The latter is generally recommended.
# Defaults can be restored by simply deleting this file and all drop-ins.
#
# Use 'systemd-analyze cat-config systemd/resolved.conf' to display the full config.
#
# See resolved.conf(5) for details.

[Resolve]
# Some examples of DNS servers which may be used for DNS= and FallbackDNS=:
# Cloudflare: 1.1.1.1#cloudflare-dns.com 1.0.0.1#cloudflare-dns.com 2606:4700:4700::1111#cloudflare-dns.com 2606:4700:4700::1001#cloudflare-dns.com
# Google:     8.8.8.8#dns.google 8.8.4.4#dns.google 2001:4860:4860::8888#dns.google 2001:4860:4860::8844#dns.google
# Quad9:      9.9.9.9#dns.quad9.net 149.112.112.112#dns.quad9.net 2620:fe::fe#dns.quad9.net 2620:fe::9#dns.quad9.net
#DNS=
#FallbackDNS=
#Domains=
DNSSEC=no
#DNSOverTLS=no
#MulticastDNS=no
#LLMNR=no
#Cache=no-negative
#CacheFromLocalhost=no
DNSStubListener=yes
DNSStubListenerExtra=0.0.0.0
#ReadEtcHosts=yes
#ResolveUnicastSingleLabel=no

```

然后进行服务的重启

```shell
sudo systemctl restart systemd-resolved
```


2025/09/22 20:02:03 [Recovery] 2025/09/22 - 20:02:03 panic recovered:
POST /startCaptureInterfaceRate HTTP/1.1
Host: [240a:a814:0:1::3]:8080
Accept: application/json, text/plain, */*
Accept-Encoding: gzip, deflate
Accept-Language: zh-CN,zh;q=0.9
Connection: keep-alive
Content-Length: 37
Content-Type: application/json
Origin: http://[240a:a814:0:1::3]:3000
Referer: http://[240a:a814:0:1::3]:3000/
User-Agent: Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36


runtime error: invalid memory address or nil pointer dereference
/root/Downloads/go/src/runtime/panic.go:262 (0xd2b018)
panicmem: panic(memoryError)
/root/Downloads/go/src/runtime/signal_unix.go:900 (0xd2afe8)
sigpanic: panicmem()
/root/Projects/emulator/backend/modules/entities/abstract_entities/node/abstract_node.go:50 (0x18d83b2)
(*AbstractNode).GetNormalNodeFromAbstractNode: switch abstractNode.Type {
/root/Projects/emulator/backend/modules/performance_monitor/performance_monitor.go:46 (0x1e7be64)
NewInstancePerformanceMonitor: normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
/root/Projects/emulator/backend/services/http/apis/performance_api.go:68 (0x1e8fdf4)
StartCaptureInstancePerformance: performanceMonitor, err = performance_monitor.NewInstancePerformanceMonitor(abstractNode,
/root/go/pkg/mod/github.com/gin-gonic/gin@v1.10.0/context.go:185 (0x13d31aa)
(*Context).Next: c.handlers[c.index](c)
/root/Projects/emulator/backend/services/http/router.go:48 (0x1e943b2)
InitRouter.CORSMiddleware.func1: c.Next()
/root/go/pkg/mod/github.com/gin-gonic/gin@v1.10.0/context.go:185 (0x13e160e)
(*Context).Next: c.handlers[c.index](c)
/root/go/pkg/mod/github.com/gin-gonic/gin@v1.10.0/recovery.go:102 (0x13e15fb)
CustomRecoveryWithWriter.func1: c.Next()
/root/go/pkg/mod/github.com/gin-gonic/gin@v1.10.0/context.go:185 (0x13e0744)
(*Context).Next: c.handlers[c.index](c)
/root/go/pkg/mod/github.com/gin-gonic/gin@v1.10.0/logger.go:249 (0x13e072b)
LoggerWithConfig.func1: c.Next()
/root/go/pkg/mod/github.com/gin-gonic/gin@v1.10.0/context.go:185 (0x13df931)
(*Context).Next: c.handlers[c.index](c)
/root/go/pkg/mod/github.com/gin-gonic/gin@v1.10.0/gin.go:633 (0x13df3a0)
(*Engine).handleHTTPRequest: c.Next()
/root/go/pkg/mod/github.com/gin-gonic/gin@v1.10.0/gin.go:589 (0x13deed1)
(*Engine).ServeHTTP: engine.handleHTTPRequest(c)
/root/Downloads/go/src/net/http/server.go:3210 (0x10ce50d)
serverHandler.ServeHTTP: handler.ServeHTTP(rw, req)
/root/Downloads/go/src/net/http/server.go:2092 (0x10acc8f)
(*conn).serve: serverHandler{c.server}.ServeHTTP(w, w.req)
/root/Downloads/go/src/runtime/asm_amd64.s:1700 (0xd31020)
goexit: BYTE    $0x90   // NOP
