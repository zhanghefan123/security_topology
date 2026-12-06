# 通用链路丢包

在拓扑画布右键链路，打开“链路故障配置”，默认显示“通用链路丢包”。该功能不依赖 SEC_PATH_MAB 或节点 HTTP 服务，只有 OSPFv2 的拓扑也可使用。另一个选项卡保留原有 SEC_PATH_MAB 认证值篡改配置。

正向指画布的 source → target，反向为 target → source。两个方向各自设置 0–100%，也可以勾选相同概率。例如正向 10%、反向 0%，只对正向出口随机丢包。0% 关闭本功能注入的随机丢包，不表示网络中不存在其他丢包来源。

作用范围是该 veth 出口的全部报文，包括 TCP、UDP、TCP ACK、OSPF、ARP、SEC_PATH_MAB 数据与反馈等。高丢包率可能导致 OSPF 邻居失效、路由变化或 TCP 重传。没有对控制报文做豁免。

## 配置与生命周期

- 未启动时，“确定”修改画布配置；保存拓扑后可用于后续启动。
- 已启动时，“应用到运行拓扑”仅修改本次运行。勾选保存并完成拓扑命名保存，才更新持久化配置。
- 运行值从内核 netem 回读；不能用启动配置替代当前值。
- 两个方向依次应用，分别报告成功或失败，不承诺跨方向原子切换。出现部分失败或超时时刷新并重试，不能把未知值当成 0%。
- 拓扑销毁时队列随 veth 消失；新拓扑只加载自身保存的配置。

拓扑 JSON 的每条 link 增加两个独立字段，单位为 ppm，取值为整数 0..1000000；缺省为 0：

```json
{
  "edge_id": "ui-edge-example",
  "forward_loss_ppm": 100000,
  "reverse_loss_ppm": 0
}
```

这里省略了原有的 source_node、target_node、link_type。`forward_fault` / `reverse_fault` 仍专属于 SEC_PATH_MAB，不复用其中的 drop_ppm。

## 实现与接口

后端提供 `POST /getTopologyLinkLoss` 和 `POST /setTopologyLinkLoss`。读取请求为 `{"edge_id":"..."}`；修改请求增加 `forward_ppm` 和/或 `reverse_ppm`。返回 forward/reverse 的 fault.loss_ppm、applied 和 error。

接口沿用认证与拓扑生命周期锁；后端从当前拓扑查找节点 PID 和接口名，不接受客户端指定任意接口。通过目标网络命名空间内的 Netlink 句柄读取和调整 netem。已有 netem 使用 QdiscChange，只改变随机丢包概率及其相关性，保留时延和带宽子队列；没有 netem 时按需创建。遇到其他根队列则明确拒绝，避免覆盖未知的整形策略。启动时先配置时延、带宽，再应用丢包率。

通用丢包与 MAB 故障可能叠加，且不纳入 MAB 自动故障计划、oracle 版本及 regret 排名计算。需要严格按故障计划计算 regret 时，不应额外手工叠加未建模的通用丢包。

本次只完成源码静态检查。Linux 上的实际丢包率、队列保留与 OSPF/TCP 行为需要部署后验证。
