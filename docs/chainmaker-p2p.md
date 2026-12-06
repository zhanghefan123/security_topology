# ChainMaker P2P 的 LiR、路径验证与全节点 MAB 承载

本功能接管 ChainMaker 节点之间的真实 IPv4/TCP P2P 连接，包括共识、区块同步等复用该连接的消息。没有改变共识消息格式、证书或加密逻辑。SEC_PATH_MAB 由独立 UDP 探测指导 TCP 非采样选路，详见 [探测与异步反馈](chainmaker-probing.md)。

## 镜像构建

本系统使用的 Dockerfile 位于 `images/chainmaker/Dockerfile`。Go 1.18.10 工具链只在构建阶段下载、校验和使用，运行阶段继承 `lir_node:latest`。统一构建入口自动准备内部运行目标及 `lir_node`，不再单独构建 `go_env`、`python_env` 或 `ubuntu_with_software`。完整结构见 [镜像说明](base-image.md)。

在 `security_topology` 项目根目录执行：

```bash
bash images/chainmaker/build.sh
```

脚本默认使用同级 `chainmaker-go-new/` 作为构建上下文，里面必须同时包含 `chainmaker-go/go.mod` 和 `zeusnet/go.mod`。这是因为 ChainMaker 使用 `replace ... => ../zeusnet`。源码位置不固定时传入上下文目录，第二个参数可覆盖镜像标签：

```bash
bash images/chainmaker/build.sh /path/to/chainmaker-go-new chainmaker:latest
```

Dockerfile 的位置与构建上下文分开：不要直接在 `images/chainmaker` 下执行 `docker build .`。脚本通过 `-f` 指定统一 Dockerfile，继续采用源码上下文中的 `.dockerignore`，不会复制源码到 images，也不会删除宿主机数据或清理构建缓存。

后端镜像管理 CLI 已调用同一脚本，仍从 `chainmaker_project_dir` 配置读取 ChainMaker 项目目录，并使用其父目录作为上下文。CLI 与其他 images 命令一样从后端 `bin` 目录运行，镜像名称仍为 `chainmaker`。

原 `make final_image` 入口保留，会调用统一脚本，并继续生成 `chainmaker:latest` 和 `chainmaker:${VERSION}` 标签。非默认仓库布局可覆盖脚本位置：

```bash
# 在 chainmaker-go 项目目录运行
make final_image CHAINMAKER_IMAGE_BUILD_SCRIPT=/path/to/security_topology/images/chainmaker/build.sh
```

ChainMaker 源码仓库中其他上游开发用 Dockerfile/Makefile 目标保持独立，不是本系统的构建入口。脚本使用 Bash，Docker 构建需要支持现有 Dockerfile 的 BuildKit 缓存挂载。本次迁移仅静态核对入口和路径，未构建镜像或运行容器。

## TBFT 提案超时配置

`resources/configuration.yml` 的 `blockchain.chainmaker` 使用链配置参数名：

```yaml
TBFT_propose_optimal: true
TBFT_propose_timeout: 10          # 秒
TBFT_propose_timeout_optimal: 100 # 毫秒
```

后端只在 TBFT 模式下将这三个参数写入所有节点共用的链配置模板 `consensus.ext_config`，
值分别为字符串 `"true"`、`"10s"`、`"100ms"`。两个超时必须大于零，且不能超出 Go duration 范围。
Raft 不写入这些参数。开启优化不代表所有轮次只等待 100 毫秒；是否采用优化超时由 TBFT 的提案节点状态判断。

旧 YAML 名称 `optimized_proposal_enabled`、`proposal_timeout`、`optimized_proposal_timeout`
不再接受；更新远端配置时需同步改名。HTTP JSON 字段和数值单位保持兼容，已有实验覆盖参数仍可使用。
ChainMaker 不再从 Zeusnet 环境变量读取这三个参数，需同步更新后端、重新构建 ChainMaker 镜像，
停止并重新创建拓扑。镜像构建会编译当前 ChainMaker 与 Zeusnet 源码；仅更新后端并复用旧镜像会因旧环境变量缺失而启动失败。
修改默认配置不会热更新已运行的链；单次启动请求中的显式覆盖值优先于默认配置。

## 使用

在固定拓扑中放置至少两个 ChainMaker 节点，中间节点使用 Router。点击启动拓扑，开启所需网络能力，再选择 **ChainMaker P2P 承载协议**。LiR 和四种单播路径验证协议均使用类型 2 哈希路由表，并要求 SEC_PATH_MAB 关闭。每个 ChainMaker 到其他 ChainMaker 都必须存在有效路径。

| 承载协议 | `protocols.chainmaker_p2p` | 必须开启的能力 |
| --- | --- | --- |
| 普通 IPv4 | `IP` | 保持原有通信方式 |
| LiR | `LIR` | LiR |
| ICING | `ICING` | 路径验证 |
| OPT | `OPT` | 路径验证 |
| SELiR | `SELIR` | 路径验证；后端 `selir_variant` 为 1 或 2 |
| EPIC | `EPIC` | 路径验证；后端 `epic_variant` 为 1 或 2 |
| 全节点自动学习 | `SEC_PATH_MAB` | 路径验证、固定批次策略；所有 P2P 方向均使用 MAB |

默认值为普通 IPv4；仅勾选 LiR 或路径验证不会自动接管区块链流量。旧配置未提供该字段时保持普通 IPv4。选择 ICING、OPT、SELiR 或 EPIC 时可以关闭 LiR，无需同时开启两个能力。SELiR 和 EPIC 的版本沿用后端拓扑配置，本入口不修改内核协议版本。

协议选择随拓扑保存。更换承载协议需要停止并重新创建拓扑，不支持在线切换现有 TCP 连接。SEC_PATH_MAB 为每个目标维护独立学习状态，启动时自动生成所有方向，无需选择节点对。

## 数据与控制路径

```text
ChainMaker / LibP2P / TCP
  → 按对端业务 IPv4 与 P2P TCP 端口匹配策略路由
  → pv0 封装原 IPv4 报文并通过所选 LiR / 路径验证协议转发
  → 对端 pv0 还原报文
  → 原生 TCP / LibP2P / ChainMaker
```

主动连接按目标 P2P 端口匹配；被动连接的回程按本地 P2P 源端口匹配，两者都限定对端业务 IP。首次主动查路由还没有选定源 IP，所以策略规则不限定源地址，专用路由设置本节点业务地址为源地址。现有 ChainMaker 配置生成器已经将 P2P 监听及种子节点绑定到业务 IP。

RPC、监控、网络控制和 Zeusnet 管理接口使用原有路由。专用路由表沿用统一 native 运行时的 `10990`，P2P 规则从优先级 `10000` 开始按对端分配。启动时拒绝规则优先级冲突；专用表保留 unreachable 默认路由，防止映射路径缺失时回退到普通 IP。

内层 MTU 为 576，路由公告 MSS 为 536，覆盖主动、被动 TCP 握手。实际吞吐、分段和重传行为尚未运行验证。

## 生命周期与故障处理

ChainMaker 镜像运行入口为 `/lir_node/chainmaker_start.py`。普通 IPv4 模式直接执行原 ChainMaker 命令；LiR 或路径验证模式先运行现有 `start.py container`，复用 FRR、接口、内核初始化及 HTTP 服务。Zeusnet 在该模式下不再重复启动 FRR。

网络服务就绪后，通过各节点受锁保护的 `/prepareNativeTransport` 准备端点及中间转发节点。随后安装本节点到所有 ChainMaker 对端的持久映射、策略路由，再启动区块链进程。固定协议模式下两个方向使用同一选定协议；MAB 模式所有 ChainMaker 之间的 P2P 映射均使用协议 16。每个节点先准备到所有对端的初始学习路径、预算及映射，公布本端准备完成，再通过 `/chainmakerP2PStatus` 等待所有对端准备完成，之后启动业务；准备阶段不互相等待业务进程，等待支持停止和超时。清理使用每个映射实际的协议编号。映射不绑定页面测试任务的短期租约。

后端启动步骤等待 `/chainmakerP2PStatus` 返回就绪，并核对报告的 `carrier` 与启动配置一致。该状态表示接管规则安装完成且区块链进程已启动，**不代表共识已经出块**。启动失败、网络进程退出或区块链进程退出都会终止受监督的进程；正常停止先终止区块链，再删除 P2P 规则、映射及目标路由。强制删除容器时由网络命名空间销毁兜底。

节点之间的协议映射由区块链运行期独占。不要同时向相同端点发起需要其他 native 映射的测试任务；现有内核会拒绝冲突映射。测试任务的吞吐统计与常驻 P2P 链路采样独立。

## 真实 P2P 链路着色

打开运行中的 topology 页面后，`getTopologyTraffic` 首次轮询启动常驻 P2P 采集器，以独立的 `p2p` 字段返回统计。不需要右键发起传输；后端每秒采样，停止拓扑时先关闭采集器，再移除容器。离开页面后采集继续，但仅保存当前计数和最近快照，不保存逐秒历史，也不停止区块链业务。

识别使用已下发配置中的 ChainMaker 业务 IPv4 和各节点实际 P2P TCP 监听端口。复用 IPv4、LiR、ICING、OPT、SELiR、EPIC、SEC_PATH_MAB 的报文解析；MAB 只监听数据 EtherType `0x88b6`，排除学习反馈 `0x88b7`。每个节点一个接收采样套接字，不按节点对增加采集器。native 帧解封装后一次匹配两个端点及 P2P 端口，排除 RPC、管理流量及协议控制报文。

每条物理链路在接收接口计数，汇总所有节点对的两个方向，只统计入站副本，按拓扑 edge_id 着色。TCP 载荷、重传、握手、ACK 都占用链路，因此都计数；这与 MAB 学习配额只统计载荷不同。`p2p.links` 复用现有 LinkStats 格式，其中 `forward_pps/forward_packets/forward_bytes` 表示双向汇总，`reverse_*` 不使用；不将这些包速率当作应用有效吞吐。卸载合并、采集器丢包可能影响计数，普通 IPv4 的非首分片因没有 TCP 端口不计入。

存在 P2P 采样时，拓扑着色优先显示真实业务，测试任务只显示自己的独立统计。无流量、采样异常、停止或快照过期（5 秒）时恢复链路原色；页面同时显示采样状态、最高链路包速率和采集丢包提示。SEC_PATH_MAB 更换实际转发路径后，后续报文自然反映到新的链路，不使用学习概率推算流量。

本次只调整后端采集与前端展示，无需修改内核或节点镜像。已做源码和格式静态检查，尚未编译、运行测试或实际抓包验证。

## SEC_PATH_MAB 全节点自动学习

启动时选择 **SEC_PATH_MAB（全节点自动学习）**。每个节点自动识别其他 ChainMaker，以独立 UDP 探测反馈学习到每个目标的路径。四个 ChainMaker 对应 12 个有向学习关系；每个节点共用发送、反馈和 UDP 接收线程，不为每个关系创建进程。A → B 与 B → A 的概率、批次、反馈相互独立。

页面仅保留公共参数：默认批次 30 包、学习率 0.01、最小交付率 90%，批次支持 1..60000。参数分别用于所有目标。没有节点对选择或固定学习时长，学习跟随业务生命周期运行。动态批次、路径级 MAB 尚未接入这一常驻模式。

```json
{
  "chainmaker_p2p": "SEC_PATH_MAB",
  "path_validation": true,
  "routing_table_type": 2,
  "sec_path_mab": 1,
  "chainmaker_mab": {
    "batch_size": 30,
    "learning_rate": 0.01,
    "minimum_delivery_ratio": 0.9
  }
}
```

字段位于 `protocols` 对象。旧配置中的 source、target 和 duration_seconds 不再控制业务，也不再由页面保存；重新创建拓扑会生成全节点配置。不能仅替换节点 Python 文件来升级旧运行拓扑。

后端为每个 source/target 枚举所有不重复经过节点的路径，写入源节点 `learning.peers[target_name].candidate_paths`，并标记 `path_model=simple_paths_v1`。枚举不按中间节点类型过滤，部署时由用户保证 ChainMaker 位于边缘而不承担转发。物理图和候选边的并集可以有环，单条路径不能重复节点。正反方向使用各自实际出接口的 edge_id、link_id 和故障概率，平行链路分别计数。固定批次仍使用共享真实边的 OSMD 更新，新投影直接处理不同长度候选，不再依赖 DAG 或补齐坐标。见 [候选与变长路径说明](mab-variable-hops.md)。

每个图仍限制最长真实路径 11 跳、127 条候选有向边、1124 条候选路径、8 位节点及链路编号。每对方向最多访问 100 万个搜索状态；达到搜索预算也会明确报错，不返回部分候选。单节点最多 64 个对端，任一目标不连通或超限会在创建容器前报错，不静默删除路径或退回最短路模式。只有一条路径时概率恒为 1。

## 持续探测、反馈与隔离

每个目标拥有独立 Simulator、路径与批次缓存，普通实验与 ChainMaker 共用批次账本、反馈解析和镜像更新函数。同一源节点各目标共享原始段观测，按共享版本分别更新目标模型，不复制其他目标的概率或 `loss/p`；这是共享估计变体，普通 regret 实验仍保留原估计器。详见 [共享观测口径](chainmaker-probing.md)。仅真实 UDP 探测包进入采样；TCP 数据、重传、ACK、握手均为非采样。每批发完即可重新选路，历史反馈异步结算，保存发送时的路径及实际概率。没有业务也持续探测。

每目标最多保留 64 个在途批次、总配额最多 60000 包；达到上限只暂停探测，TCP 沿当前路径继续发送。反馈依靠 epoch 与认证缓存匹配，读取冻结结果后由用户态显式 retire。UDP 载荷内的随机批次 token 防止排队旧探测消费新批次配额。数据及反馈证明公式保持原样，不再使用补偿类型标记。

候选故障参数的同步与既有模型登记机制保持一致；其他 MAB 实验不能同时占用常驻学习状态。常驻探测不提供每对端 regret 指标。配置、内核命令、异常隔离及停止顺序详见 [UDP 探测](chainmaker-probing.md)。

## 状态与清理

`/chainmakerP2PStatus` 的 learning 字段和 `/chainmakerMABStatus` 返回本节点及所有对端状态。阶段包括 initializing、prepared、learning、degraded、stopped、failed；目标探测阶段是 probing 或 probe_backpressure。单目标探测失败停止该目标的学习并保留 TCP 当前路径；全局控制器失败由监督进程终止业务。

WebShell 右侧“MAB 学习”显示 UDP 提交/发送数、TCP 带载荷业务包数、完成发送批次、反馈更新及积压。默认完成请求后 5 秒刷新，隐藏页面时暂停；查询失败保留旧数据并显示错误。选择目标可读取其有界路径概率历史，未选择时不传输完整历史。概率是选路分布，不是实际发送比例。

浏览器通过后端 `POST /getNodeMABStatus` 查询；后端验证节点、目标属于受管拓扑，并使用受管节点地址。停止时先退出 ChainMaker，再停探测与反馈，删除策略规则及映射，然后 release 内核对端缓存。内核拒绝释放仍被映射使用的状态。

## 更新与验证范围

`configuration.yml` 的 `blockchain.chainmaker.blocks_per_proposer` 会写入各节点 `chainconfig/bc1.yml` 的 `consensus.ext_config`，键为 `TBFT_blocks_per_proposer`，值为十进制字符串。默认 1，可设置为 10、100 等正整数，上限 4294967295，与 TBFT 的 32 位无符号解析范围一致；零值、负数或超出上限会在准备阶段报错。该值控制正常轮换的区块高度间隔，不是秒数；同一高度超时进入下一轮时仍可能更换提议者。

修改该参数后需使用更新后的后端重新加载配置并重新创建 TBFT 链；不会自动修改已有运行链。本项配置接通只涉及后端，无需为此重编译 ChainMaker 或内核模块。

若 `WaitChainMakerP2P` 发现进程退出、节点返回初始化错误或等待就绪超时，后端会在回滚删除容器前读取该节点最后 200 行控制台输出，最多保留末尾 64 KiB，写入本次运行目录的 `nodes/ChainMakerNode-<id>/log/startup-console.log`。错误响应和后端日志还会附带保存位置及末尾约 4 KiB 内容。读取使用独立的 3 秒超时；日志读取或保存失败会追加说明，不覆盖原始错误，也不阻止回滚。此文件包含启动器和网络子进程的控制台输出，与 ChainMaker 自己的 `system.log.*` 分开。

该诊断需要更新后端后重新触发一次启动；不能恢复此前已删除容器的控制台日志。这里只修改后端采集逻辑，不需要因此重建节点镜像。

需要同时更新后端、前端、内核模块与节点镜像。内核 status 必须报告 `mab_peer_async_probe=1`，否则节点拒绝启动全目标学习，避免旧内核把不同目标的状态混在一起。先更新内核，再依次更新 lir_node、ChainMaker 镜像并重新创建拓扑。ChainMaker 镜像仍以 lir_node 为运行基础。

本次仅做源码、调用链、语法、格式与差异检查，没有编译、构建、运行测试、启动服务或连接容器。多节点实际出块、长时间运行、丢包下的反馈归属、性能和退出清理尚未通过运行验证。
