# 统一节点配置

## Router 的路径验证能力

固网新节点统一使用 `Router`。`enable_path_validation` 控制路径验证运行时，
`enable_sec_path_mab` 控制 SEC_PATH_MAB。启用路径验证的节点统一参与验证，不再配置中间转发角色；丢包和篡改由链路的 `forward_fault` / `reverse_fault` 配置。
Web 的“路由器能力配置”支持新增默认值及已有节点设置，启动后只读。

```json
{
  "type": "Router",
  "index": 1,
  "enable_path_validation": true,
  "enable_sec_path_mab": false
}
```

普通 `Router` 缺省关闭路径验证。SEC_PATH_MAB 必须配合路径验证使用；该字段省略时，
启用路径验证的 Router 沿用后端 `secure_path_bandit.enabled`。显式 `false` 不被默认值覆盖。
策略、跳数及 MAB 实验拓扑仍取自后端配置；这里只把节点能力从独立类型中解耦。

旧 `type: "LirNode"` 仅作为兼容输入：默认启用路径验证，保留 `LirNode-N` 名称、
`lnN_idx` 接口前缀及控制端口，内部统一创建 `nodes.Router`。不再有独立 LiRNode 结构或创建器。
旧拓扑保存和恢复不会自动改名，因此可继续与既有实验脚本配合；新内置模板使用 Router。
多路径文件支持 Router/LirNode 名称回退，但混合拓扑始终优先精确匹配。
`lir_node` 镜像目录与 `lir_node_image_name` 配置名保留，它们表示共享运行镜像。


配置链路为：拓扑、接口及路径对象 → Go 内存配置 → node_config.json → Python 加载器 → 既有 Netlink 命令。
生成端直接构造配置，不再先输出旧文本再解析；LirNode 只读取 JSON，不再回退到旧文本或协议参数环境变量。

容器通过 `NODE_CONFIG_PATH=/configuration/<容器名>/node_config.json` 定位配置。
必须设置该变量；缺失、非法或版本不兼容的配置直接报错。

## schema_version = 2

| 字段 | 内容 |
| --- | --- |
| `node` | 节点身份、监听端口、协议开关和协议参数；值保留字符串，由 NodeRuntime 转换类型。 |
| `interfaces` | 本节点接口：name、link_id、source_node_id、target_node_id、peer_ipv4。ifindex 在节点内查询。 |
| `endpoints` | 全网地址映射：name、graph_node_id、ipv4、ipv6；沿用首接口地址。 |
| `routing` | unicast、multicast、multipath；每条包含 source、destination、link_ids、node_ids。 |
| `multipath` | path_count、relationships、output_links、source_segments、intermediate_segments 整数记录。 |
| `learning` | MAB 源节点所需的全网 interfaces 和 topology 对象。 |
| `srv6` | 结构化 routes、destinations 映射及 path_lengths。 |

## 统一节点启动屏障

普通拓扑的 Router（包括兼容名称 LirNode）和使用原生 P2P 的 ChainMaker 网络子进程，
以及星座中的卫星、地面站，在创建容器前由后端加入 `network_startup` 配置：模式 `mode`、本次启动的随机 `run_id`、
`wait_timeout_seconds`（当前 180 秒），以及所有本地物理接口的 `name` 和 `ipv4` CIDR。
这些字段由后端生成，不需要用户维护。统一实现位于 `modules/nodestartup`。
所有使用 `bootstrap.node` 的节点必须经过屏障；其他镜像仍使用自己的启动流程。

启动顺序为：启动容器并记录 PID → 校验存活 → 迁移 veth 并设置 UP/地址 → 设置链路参数
→ 按原有 MAB 开关设置静态邻居 → 完成其他主机网络配置 → 原子发布各节点的
`network-ready.json` → Python 校验接口 → 初始化协议及 HTTP 服务 → 后端确认服务就绪。
通知通过配置目录共享，包含 `run_id` 和节点 `name`；Python 只接受与启动时配置匹配的通知，
旧通知不会释放本次屏障。发布使用同目录临时文件和重命名。

Python 等待通知最多 180 秒，收到通知后最多用 10 秒校验所有预期接口存在、管理标志
`IFF_UP` 已设置、指定 IPv4 地址及前缀已安装。这里不要求 carrier/operstate 为 UP，
也不等待 OSPF 收敛或 IPv6 DAD。超时错误包含缺失接口或地址。没有 `network_startup`
的 lir_node 启动入口明确报错，提示更新后端并重建拓扑，不再沿用旧的无限等待或跳过检查。
`is_all_interfaces_available` 及其等待循环已删除。

星座使用 `mode=constellation`，静态拓扑使用 `mode=static`。星座启动先生成所有节点的
屏障配置，再启动容器、检查 PID、迁移初始星间接口并设置地址，随后发布通知并等待
节点控制服务。这个阶段完成后，才启动可见性控制、路由控制器和位置更新服务。
卫星检查初始星间接口；地面站的屏障接口列表为空，不等待后续动态创建的星地接口。
动态 LiR 也经过此屏障，不再因 `lir_dynamic=true` 跳过。临时没有可见卫星不属于启动失败。
星座模式的接口列表是初始基础网络清单，不是未来动态链路的全集。

启动屏障不表示首条端到端路径已经可用；业务仍需满足对应协议和当前可见性条件。
等待预算当前仍为通知 180 秒、接口检查 10 秒、服务检查 60 秒，超大星座需确认整体
创建时间不会超过预算。节点按配置校验 IPv4，不能把通过屏障等同于 IPv6 DAD 或 OSPF 已收敛。

后端在通知发布后最多用 60 秒等待受管节点的 `/trafficInfo`；返回的节点名和
`startup_run_id` 必须匹配本次启动。该标识来自进程完成初始化时保存的状态，而非重新读取
配置文件。ChainMaker 监督进程的等待预算同步覆盖网络屏障和协议初始化。

容器启动后、网络配置前、通知发布前以及服务就绪检查期间都会检查 Docker 状态。
发现停止、重启或 PID 变化时失败，不刷新 PID 后继续操作旧拓扑。任一拓扑或星座 Start
步骤失败后，额外采集容器 ID、缓存/当前 PID、退出码、OOMKilled、起止时间、重启次数及
末尾日志，并保留原始错误。诊断总预算 20 秒，每个容器最多 5 秒、保留末尾 4 KiB 日志；
HTTP 诊断正文限制 64 KiB，各节点采集结果同时写入后端日志。诊断失败不会触发删除容器。

星座启动失败会停止后台更新任务，保留容器、链路、客户端和实例供排查；显式“销毁星座”
才执行删除。需重新构建后端和 lir_node 镜像后重建运行环境；使用原生 P2P 的 ChainMaker
镜像也需包含更新后的网络进程代码。仅更新后端会使旧节点无法通过启动身份检查。

部署时需要同时更新后端和 `lir_node` 镜像；使用原生 ChainMaker P2P 时也要更新包含该
Python 运行时的 ChainMaker 镜像。旧镜像未返回启动标识时，新后端会拒绝报告启动成功。
本改动明确启动顺序并增加故障证据，不代表已经确认历史偶发 namespace 错误的根因。

无配置的路由或记录使用空数组；未使用的学习拓扑为 null。multipath 保留内核命令的字段顺序：

- path_count：`[路径数量]`，最多一条。
- relationships：`[分支节点ID, 下一节点ID, 路径数量, 路径ID...]`。
- output_links：`[目的节点ID, 链路数量, 链路ID...]`，最多一条。
- source_segments / intermediate_segments：`[段ID, 最终目的ID, 深度, 父段ID, 节点数量, 节点ID...]`。

srv6.routes 每条包含 destination、segments 地址数组和出口 interface；加载时转换成 ip -6 route add 参数。
srv6.destinations 以容器名为键，值为目的 ipv6 和目的接口 interface。

## 星座 SRv6 模式

`network.srv6_routing_mode` 支持 `static` 和 `controller`，未配置仍默认 `static`。
`static` 保留原有路由生成与容器加载方式；`srv6_enabled=false` 时两种方式均不启动。
原来的 `ospfv3` SRv6 模式已移除，旧配置需要改为 `controller`。普通非星座拓扑继续使用 `static`。

集中控制模式示例（仓库默认配置已切换）：

```yaml
network:
  srv6_enabled: true
  srv6_routing_mode: controller
  frr_enabled: true
  ospf_version: ospfv3
```

控制器本身不依赖 OSPF。FRR 可同时开启，OSPFv3 独立维护普通 IPv6 路由，不再强制关闭 `EnableFrr`。每个节点使用 `fd00:5ea:<类型>:<ID>::1/128` 作为普通 IPv6 业务地址，由 FRR 配置到 lo，通过只允许该地址的 connected 重分发策略发布。业务接口使用 point-to-point、hello 5 秒、dead 20 秒，并通过接口前缀过滤器排除 SRv6 的四个专用地址池，避免为严格邻接发布替代路径。
切换模式必须停止并重建星座，不能沿用仍运行旧路由守护进程的容器。

后端统一管理普通卫星、LiR 卫星和地面站，维护有效链路图、所有源到目的的路径、链路到受影响源的索引，以及各节点成功下发的路由缓存。
- 星地链路建立、删除或切换由 `security_topology` 主动通知。
- 每个节点订阅 Netlink 接口通知；两端都满足 UP 和 LOWER_UP 才纳入图，因此 `ip link set down/up`、接口删除和重建也能触发更新。
- 连续事件合并 20 毫秒处理；新事件会取消旧计划尚未提交的更新，下一轮读取新的拓扑快照。
- 链路删除仅重新计算使用该链路的源节点；链路新增或恢复会重新计算全部源节点，以发现新出现的更短路径。算法采用等权最少跳数 BFS，并稳定选择等价路径。
- 每秒仅检查容器网络命名空间是否存活，并重试失败工作；没有拓扑变化时不重新计算路径。每 30 秒通过 Netlink 重新读取状态，修复遗漏通知或外部路由修改。

例如路径 A→B→C→D：A 的第一跳被固定到 A—B 链路，封装顺序为 `[B→C 的 End.X SID, C→D 的 End.X SID, D 的 End.DT6 SID]`。底层 Netlink 编码按 SRH 的反向存储顺序排列。
每条有向邻接使用独立 SID，以及独立的对端 IPv6 /128 下一跳；邻接代际由双方节点、接口名、ifindex 和容器代际识别。接口重建、星地切换后不会把旧 SID 重新绑定到另一条链路。
End.X 的下一跳通过带固定设备与 onlink 标志的 /128 路由约束；入口首 SID 也有明确的直邻 /128 路由。保留前缀的 unreachable 路由阻止失效 SID 或下一跳落到其他普通路由上。

保留地址空间：
- `fd00:5e6:<类型十六进制>:<ID十六进制>::1`：本地 End.DT6 SID，查本地表 255。
- 同一节点的 `::2/128`：`sr0` 上的节点地址；Locator 字段仅用于地址分配，不再由 OSPF 通告。
- `fd00:5e7:<类型十六进制>:<ID十六进制>::1/128`：lo 上的业务地址。
- `fd00:5e8::/32`：按本次控制器实例和邻接代际分配的 End.X SID。
- `fd00:5e9::/32`：按邻接代际分配的接口 /128 地址。
- `fd00:5ea:<类型十六进制>:<ID十六进制>::1/128`：普通 IPv6 稳定业务地址，不属于 SRv6 控制器管理范围。

不要把这些前缀用作其他地址池。应用通过 `srv6.destinations` 或普通卫星的 `route/ipv6_destination.txt` 获取业务地址。启动文件的 `srv6.routes`、`path_lengths` 为空，动态路径保存在控制器内存中；schema_version 保持 2。

每节点复用一个 Netlink Handle。路由、地址和接口操作不启动 Docker CLI、`ip` 或 `vtysh`；仅新接口的 sysctl 初始化需要在专用线程中进入对应 netns 并直接写 proc。没有每条路由的 namespace 切换。
下发按三个阶段执行：先安装邻接地址、下一跳和 End.X 依赖，再切换入口策略，最后删除不再需要的旧路由和地址。前一阶段未成功，不进入后一阶段；每条 ACK 成功后独立更新缓存，失败条目重试。只管理主路由表中协议号 196 的路由。
同一节点顺序写入，不同节点最多并行 4 个；这是增量逐条 ACK，不是内核批量事务。没有路径时保留对应业务 /128 的 unreachable 路由。
容器退出或网络命名空间变化后，关闭旧订阅与 Handle，通过 Docker SDK 获取当前 PID，再重新初始化；正常路由更新不调用 Docker API。退出或启动失败会释放所有连接。Netlink 收发超时为 2 秒。

当前按链路连通性和跳数选路，不按传播时延或负载优化；仅丢包但接口仍 UP 的故障需要额外探测，不能由接口事件直接发现。长路径的 SRH 会增加报文开销，数据面仍受 MTU 限制；不保证切换期间无丢包，也不提供全网原子更新。
部署时更新后端和统一的 lir_node 镜像，然后重新创建星座。卫星统一命名为 Satellite-N，静态 SRv6 模式保留。

node_id 仍是节点实例编号，graph_node_id 是图编号加一。接口、学习拓扑及路由保持各自原有编号语义。
此次调整配置传递方式，不引入组播 IP 到成员 ID 的内核映射，也不改变目的 IP 或 IP_OPTIONS 的含义。

## 生成与加载

- 普通拓扑：基础节点配置、单播/组播、多路径及 SRv6 在内存中生成，创建 LirNode 容器前写入 JSON。
- Satellite、GroundStation 和 Router：使用同一结构和加载器，创建容器前写入 JSON；卫星及地面站禁用路径验证和 SEC_PATH_MAB，仅启动 IP/SRv6 服务。
- MAB 的原始输入仍来自 `resources/online_topologies/sec_path_mab_topology.json`，其内容嵌入源节点 JSON，不再复制为另一份运行时配置。
- 节点启动读取 node 和本地接口；客户端读取地址映射与 SRv6 目的信息。
- /loadRoutes、/loadMultipathTable、/initOsmd 在请求边界重新读取配置；同一次多路径或学习初始化使用同一份快照。
- 多路径重新生成先重置内存中的多路径字段，再生成新数据并更新各节点 JSON，不再删除或解析旧文本。

容器端配置通过同目录临时文件和 rename 发布，在目标 Linux 系统上为单节点原子替换；多节点发布和内核加载不是全网事务。
重新生成后仍需调用原有加载接口，不会自动切换正在运行的实验。

## 保留的文件与升级

FRR 继续使用它要求的原生配置。其他独立镜像（如 MaliciousNode）仍可使用自己的文本格式。
LirNode 中统计输出、日志和 /proc 系统信息读取不属于这套配置输入。
旧生成目录里的文本文件不会被自动清理，但新 LirNode 不再读取它们。
在线学习率、批次参数及恶意节点时间表仍由既有 HTTP 实验接口设置。

后端与 LirNode 镜像需要同步更新，重新生成拓扑配置并重建容器。版本 1 JSON 不再接受。
本次仅做静态检查，没有运行测试、启动容器、加载内核模块或执行实验；运行验证由使用者完成。
