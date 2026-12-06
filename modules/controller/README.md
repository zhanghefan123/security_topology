# 星座路由控制器

`lir/` 和 `srv6/` 分别实现 LiR 与 SRv6 的路由控制。公共代码提供拓扑输入、单位跳数选路和运行接口；协议自己的设备检查、路由安装和恢复流程保留在子包中。

## 数据来源

`entities` 负责节点、接口、链路和换星状态。`constellation_controller.go` 是两种协议共用的适配入口：

- `routingNode()` 从已有 `nodeconfig.Endpoint` 复制节点名称、图节点 ID、控制端口和服务地址，从 `NormalNode` 获取 PID，从节点配置读取接口前缀。`controller.Node` 直接嵌入 `nodeconfig.Endpoint`。
- `routingLinkSnapshot()` 在星座锁内读取 `AbstractLink`、`NetworkInterface`，统一过滤未连接的星地链路和被极区规则关闭的星间链路，返回值拷贝。控制器不持有可变实体指针。
- 快照中的 IPv4 保留实体的 CIDR 表达，由 LiR 解析；SRv6 不依赖底层 IPv4 地址。

图节点 ID、节点在各自角色中的编号、接口命名编号和 Linux ifindex 的语义不同。实际接口状态与接口重建后的实例身份仍由控制器检查，不能用实体中的 `Ifidx` 替代 Linux ifindex。

LiR 使用 `nodeconfig.Route`，动态接口通过嵌入 `nodeconfig.Interface` 增加 `ifindex`。JSON 原有字段名称保留，复用类型同时提供 `source` / `source_node_id`；现有 Python 控制接口读取所需字段。动态 LiR 链路 ID 继续由其运行状态分配，不使用可能为 `-1` 的地面站初始 `LinkIdentifier`。

SRv6 节点在公共节点身份之外组合 `nodeconfig.SRv6`，其 SID、地址、路由表句柄和命名空间代次留在 SRv6 子包。

## 公共选路与协议差异

`Adjacency()` 对协议筛选后的有向边建立有序邻接表；`ShortestPaths()` 使用每跳 cost=1 的 BFS。协议分别传入排序规则、目标节点和最大跳数：

- LiR 保留按节点 ID、链路 ID 排序、64 跳上限、等跳数优先使用仍有效旧路径，以及 MTU 和内核快照失效检查。
- SRv6 保留按节点名称、链路实例排序，删除链路时只重算受影响源节点，增加链路时重算全部源节点；SRH 容量检查继续在生成 SRv6 路由时执行。

两种协议可以对同一逻辑拓扑筛选出不同的可用边，因此共用算法而不强制共用一份最终路径结果。

## 生命周期

星座持有 `[]controller.Worker`，统一发送拓扑变化通知，使用原有 `ServiceContext` 取消任务、`updateWorkers` 等待退出。`Notify()` 不进行网络 I/O，也不读取星座拓扑，允许在星座锁内调用。

SRv6 保留同步准备、事件唤醒与取消旧计划；LiR 保留轮询、版本检查、发送门控和分阶段快照提交。两种协议的提交版本和更新事务独立。

LiR 使用说明见 [星座 LiR](lir/README.md)。本次重构仅做源码静态检查，未编译、未运行测试或网络实验。
