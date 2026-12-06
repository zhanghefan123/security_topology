# 星座代码组织

`constellation` 是星座生命周期的编排入口。HTTP 层继续使用本包的
`NewConstellation`、`Parameters`、`Init`、`Start`、`Remove` 和查询方法。
协议算法仍在 `modules/controller/lir`、`modules/controller/srv6`，不放进实体包。

## 从哪里开始读

| 职责 | 文件/目录 | 边界 |
| --- | --- | --- |
| 实例与依赖 | `constellation.go` | 组合逻辑拓扑、运行资源、可见性状态 |
| 初始化流程 | `init.go`、`build.go` | 声明初始化顺序、幂等标记、生成节点配置 |
| 启动流程 | `start.go` | 声明启动顺序，调用容器与链路准备操作 |
| 生命周期与清理 | `lifecycle.go` | 后台任务、路由控制器、流量管理、资源清理与失败诊断 |
| 支撑服务 | `services.go` | etcd/位置服务容器、初始元数据发布 |
| 位置更新接入 | `position.go` | 将已校验的位置帧应用到共享状态，处理就绪通知 |
| 动态星地链路 | `ground_links.go` | 星地事件、换星、链路创建/删除与时延更新 |
| 星间可见性 | `visibility.go` | 极区/遮挡判定状态、链路操作与重试 |
| 路由接入 | `routing.go`、`lir.go`、`srv6.go` | 统一拓扑快照与控制器生命周期、协议配置适配 |
| 业务与查询 | `traffic.go`、`view.go` | 流量管理接入、节点详情、运行快照、映射及打印 |
| 参数模型 | `internal/model`、`parameters.go` | 参数校验；外层通过类型别名保留原名称和 JSON 字段 |
| 几何计算 | `internal/geometry` | 轨道参数、TLE 角度与地球遮挡计算，无容器/etcd 操作 |
| 逻辑拓扑构建 | `internal/builder` | 显式接收配置，生成节点、子网和链路，不操作运行容器 |
| 位置订阅 | `internal/positionwatch` | etcd 快照/监听/重同步、完整帧校验，通过回调交付结果 |

公共步骤执行器位于 `modules/lifecycle/steps`，星座与固定拓扑共同使用。
它负责按声明顺序执行、启用过滤、进度、耗时日志和错误包装；不自动回滚，
不接管各步骤的幂等标记和资源清理。新增步骤使用 `steps.Step`，避免再复制执行循环。

## 依赖方向

```text
HTTP 生命周期与查询
          ↓
constellation（编排、实体状态应用）
    ├─ internal/builder → internal/model → internal/geometry
    ├─ internal/positionwatch → 通过回调交付位置帧
    ├─ modules/lifecycle/steps
    └─ controller / nodestartup / trafficviz / nodeinspect
```

内部组件不反向导入 `constellation`，也不通过 `ConstellationInstance` 读取状态。
全局实例只供上层定位当前星座；构建和路由配置使用当前接收者自己的图。
`Builder` 接收网络与星座配置，`Watcher` 接收客户端、键、节点身份、时间限制和回调。

## 状态与并发约定

- `builder.State` 保存逻辑节点、链路、子网、图和参数。主对象嵌入该状态，保留已有字段访问方式。
  仓库内实例通过 `NewConstellation` 创建；外部代码应使用构造函数，不能再用旧的扁平字段复合字面量创建实例。
- `runtimeResources` 保存后台任务、取消函数、协议控制器、流量管理器、服务节点与已创建链路。
  `launch` 必须发生在清理开始等待后台任务之前。
- `visibilityState` 保存星间链路可见性、重试队列、位置帧时间和就绪通道。
- 生命周期入口仍由上层生命周期锁串行化。运行期共享状态由 `stateMu` 保护；
  位置订阅回调串行执行，回调内由主包完成加锁和状态应用。
- 销毁仍先停止流量任务、取消并等待后台协程，再清理容器和链路；清理失败的资源保留记录以便重试。

本次没有改变星地换星时持锁操作链路的边界，也没有把所有全局配置读取迁出主包。
若后续调整这两处，应单独设计状态提交与配置生效语义，避免在目录整理中混入行为变化。

## 本次整理保持的行为

初始化和启动的步骤顺序及启用条件保持；同轨/跨轨链路共用 `addISL`，仍按原顺序分配子网、链路 ID 和接口编号。
位置帧的 PID、完整性、数值、时间校验及重新订阅流程保持。
LiR 地面站端点策略、分段编码支持、增量提交，以及 SRv6 的路由安装流程保持。
公共执行器统一了日志格式，并用 `%w` 保留初始化错误链。

仅进行了源码解析、导入/声明/调用关系检查、差异核对和 `gofmt`。
没有构建后端、运行测试、启动服务或连接实际容器；运行期等价性仍需在实验环境验收。
