# ChainMaker UDP 探测指导 TCP 选路

ChainMaker 的 TCP 数据、重传、握手和 ACK 都由 SEC_PATH_MAB 非采样包承载。只有独立 UDP 探测进入固定批次学习，没有业务时仍持续探测。UDP 接收器只消费探测载荷，学习反馈由原有内核验证机制产生。

## 配置

`protocols.chainmaker_mab` 示例：

```json
{
  "batch_size": 120,
  "learning_rate": 0.01,
  "minimum_delivery_ratio": 0.9,
  "probe": {"peer_pps": 1000, "node_pps": 3000, "payload_bytes": 512}
}
```

`batch_size` 是每个对端每批的总探测包数，默认 30，范围 1..60000。探测默认每对端 1000 pps、每节点共享上限 3000 pps，二者范围均为 1..10000。`payload_bytes` 默认 512，范围 16..548，包含 16 字节的批次标识，不包含 IP、UDP、SEC_PATH_MAB 头。固定 UDP 端口 39090 由节点控制器独占，冲突会使准备失败。

删除了旧 `compensation` 配置及补偿报文类型，不兼容旧控制器。后端 JSON/YAML 边界拒绝旧配置字段；前端重新保存拓扑时只输出新的 `probe` 字段。需检查并保存探测参数后重新创建拓扑。

## 批次流程

1. 启动 UDP 接收端，建立每个对端的模型及初始路径，安装 TCP 和探测 UDP 的策略路由；等待所有对端完成准备后激活探测。
2. 每批只提交规定数量的 UDP 包。每包携带 magic、epoch、随机 token；内核拒绝旧批、错误标识及配额外探测。TCP 不消费探测配额。
3. 内核确认本批已经发完，就按当前最新模型选择下一批路径。UDP 与 TCP 共用当前路径，不等待上一批反馈，也不在反馈到达的一刻直接切换当前路径。
4. 独立反馈线程等待历史批次达到 RTO，读取冻结结果，根据该批历史路径推算段损失，提交到本源节点的共享观测表，然后释放其缓存。共享表定期发布新观测，各目标分别投影更新自己的选路概率。反馈处理、模型更新与发送通过临界区协调；不承诺 Python 调度零延迟。

例如每批 120 包、目标 1000 pps，理想约 120 ms 发完第一批。即使其反馈尚未结算，仍可发送第二批；第一批反馈之后抵达时更新模型，随后的批次边界使用最新模型。实际间隔包含控制、调度及背压开销，不保证固定 120 ms。

## 跨目标共享的范围与算法口径

同一源节点 A 的 A→B、A→C 共用一张真实有向边观测表；其他源节点不共享此表。边由 edge_id 关联，并校验源节点、目的节点和出链路编号一致；反向边、平行边分别处理。各目标保留独立候选路径、OSMD 状态、批次、实际发送概率和内核上下文。

例如 A→B 的探测经过 A→R→B，推算 A→R 的损失为 0.2。若 A→C 的候选也经过 A→R，它会在下一次共享发布中使用这条观测；R→B 只影响包含该边的候选。不会把 A→B 的路径概率或 `0.2 / p_AB` 复制给 A→C，也不会修改已经发出的批次快照。

共享估计采用 `shared_edge_observation_mirror_v1`：按每批最后提交的单调时间划分 100 ms 桶，每条边保留最新桶。桶内先对每个贡献目标的有效批次取均值，再对目标等权平均；不是按目标流量累计梯度。发布间隔至少 100 ms，只发布有新观测的边；同一发布版本在每个目标最多处理一次。旧桶迟到不能覆盖新桶，批次 sequence 去重且不随内核 epoch 回绕。

观测超过 5 秒变为未知，不生成零损失反馈，也不反复应用旧损失。未观测边没有梯度，已学到的模型权重保留；新探测反馈恢复后继续更新。100 ms 与 5 秒目前是 `learning/feedback/shared_quality.py` 中的集中常量。

**这是 ChainMaker 的共享观测镜像更新变体**：将共享段损失按现有损失类型转换后作为梯度，不做单目标的 `loss / p` 校正，不能宣称等价于原单目标无偏 OSMD，也不沿用其 regret 理论保证。普通 UDP regret/throughput 实验仍使用原单目标发送概率校正，未接入共享表。两类入口共用解析、更新与投影实现，通过显式参数区分估计器。

## 公共实现入口

| 职责 | 共用实现 |
| --- | --- |
| 在途批次、不可变概率快照、反馈关联、回收 | `learning/batching/ledger.py` |
| 段反馈解析与模型更新 | `learning/algorithms/link_feedback.py`、`learning/feedback/link.py` |
| ChainMaker 源节点共享观测 | `learning/feedback/shared_quality.py` |
| UDP 非阻塞提交及暂时错误分类 | `traffic/transports/udp/datagram.py` |
| 内核统计表与认证缓存的成对创建、就绪判断、释放 | `path_validation_module/src/mab/batch.c` |

普通实验继续使用自己的发送进程和绝对时间节拍；ChainMaker 继续使用节点/目标令牌桶。两者共用机制，不合并运行上下文、控制命令或发送预算。ChainMaker 不再从 throughput 策略文件导入更新函数。

## 有界缓存与异常

每对端最多保留 64 个未结算批次，且这些批次的配额总和最多 60000 包。达到上限暂停新探测批次，TCP 继续使用当前路径。按包令牌桶最多积累八包预算，对端轮转共享节点预算，不无限追赶准备期或等待期的欠额。

短暂不可写重试，提交成功才推进包数。长期提交失败、内核发送失败或批次计数不一致会停止该对端探测，状态为 failed；控制器显示 degraded，保留最后路径供 TCP 继续运行。全局初始化失败或控制器故障仍由监督进程终止业务。停止时先退出 ChainMaker，再停止探测与反馈线程，关闭 UDP 接收器，移除映射，最后释放历史缓存；未结算批次不伪造反馈。

状态单独记录应用探测提交数 `probe_submitted`、内核探测发送数 `probe_packets`、带载荷 TCP 包数 `business_packets`（含重传）、完成发送批次 `completed_batches`、已结算反馈批次 `feedback_batches`、模型更新次数 `model_updates` 和未结算批次 `inflight`。`shared_applied_version` 表示该目标已处理到的共享版本，不等于更新次数；没有相关新边观测时不更新。`shared_quality` 包含共享版本、有效观测数、重复/过期观测计数；选择目标时返回其候选边的观测损失、年龄和贡献目标数。这些计数都不是对端实际收到数量，UDP 探测不计入 TPS 或 TCP 链路着色。

## 升级和验证边界

需要同步更新内核模块、后端、前端，以及 lir_node/ChainMaker 镜像并重新创建拓扑。内核能力标志是 `mab_peer_async_probe=1`。新路由命令统一为：

```text
mab-peer-route <target> <path> <batch> <actual_hops> <token> <links_csv> <nodes_csv> <counts_csv>
mab-peer-feedback <target> <epoch>
mab-peer-retire <target> <epoch>
```

不再保留旧 route-v2、补偿命令或串行等待反馈流程。普通 UDP regret/throughput 实验不通过这个常驻控制器，入口仍仅支持 UDP。

本次仅做静态检查，未构建、运行测试或联调容器。吞吐、跨节点启动、延迟 ACK 及停止回收需要在目标 Linux 内核运行验证。UDP 学到的是 UDP 探测质量；选择性正确处理 UDP、破坏 TCP 的攻击不在该探测机制的保障内。
