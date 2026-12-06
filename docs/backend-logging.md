# 后端 HTTP 服务日志

正常启动继续使用 `./cmd http_service`，默认只显示 INFO 及以上日志。
排查问题使用 `./cmd http_service --log-level debug`；命令行参数优先于 YAML。

Linux 后端启动时，在初始化 HTTP 路由之前，与 MPLS 准备一起执行
`net.core.wmem_max`、`net.core.wmem_default`、`net.core.rmem_max`、`net.core.rmem_default`
四项 `sysctl -w`，值均为 `167772160`（160 MiB）。
以 `sudo ./cmd http_service` 或由 root 身份的实验 CLI 启动后端即可自动应用；
`run-batch` 等命令会经过该后端启动入口。四个设置分别尝试，失败与 MPLS 一样记录 WARN，服务继续启动；
全部成功时记录 INFO。只修改本次开机的运行值，每次后端启动重新应用，不写 `/etc/sysctl.d`。
镜像管理、帮助等不启动 HTTP 后端的命令不执行这些设置。socket 收发缓冲与 native worker 的队列容量独立。
修改 Go 源码后，需要更新后端可执行文件才能生效。

## 配置

`resources/configuration.yml` 的 `logging` 独立于 Fabric、ChainMaker 等容器日志配置：

```yaml
logging:
  level: info
  task_directory: ../logs/tasks
  task_max_size_mb: 10
  task_keep_files: 20
  slow_request_ms: 2000
```

相对目录基于后端启动时的工作目录，启动时转换为绝对路径。省略整个配置块时使用以上默认值。
日志级别先于宿主机准备工作生效；配置错误或 HTTP 监听失败会返回非零退出码。

## 终端输出

- INFO：服务启动、拓扑阶段完成及耗时、外部任务开始与完成。
- DEBUG：正常轮询、节点配置、目录切换、单笔 Fabric 交易等细节。
- WARN：HTTP 4xx、慢请求、可恢复的异常。
- ERROR：HTTP 5xx、外部命令失败、服务启动失败及 panic。

成功的 HTTP OPTIONS 及高频状态/流量轮询不在默认级别逐条输出；失败和慢请求仍记录。
HTTP 服务不显示动态终端进度条，页面继续使用原来的进度接口。
不会记录 HTTP 请求正文或认证令牌。容器内日志仍通过 `docker logs` 查看。

## 外部任务日志

HTTP 服务启动时启用任务输出捕获，交互式 CLI（包括镜像构建）的实时输出方式保持原样。
任务日志形如 `task-20261115-201000-123456.log`，终端记录其绝对路径和任务名称。
每 30 秒打印一次仍在执行的提示；该提示只表示进程未退出，不证明子进程持续取得进展。
失败时记录退出码及最多 4 KiB 的末尾输出。

每个日志分段最多 `task_max_size_mb` MiB：`.log` 保留开头，`.log.1` 保留最新分段，
超过两段时可能省略中间输出，并在最新分段标记截断。默认每任务归档上限约 20 MiB。
完成时按时间保留最近 `task_keep_files` 个任务及其分段，不删除正在运行任务的日志。

Fabric 的通道创建、链码打包/安装/审批等命令实时写入任务日志，不再等命令结束后才输出。
脚本仍保留一个每任务独立的临时命令结果文件供 JSON/grep 检查；正常退出后删除。
该临时结果文件不截断，以免改变脚本判定结果；进程被强制终止可能留下 `command-*.tmp`。
直接手工运行 Fabric 脚本时，没有 `FABRIC_COMMAND_LOG` 环境变量，仍采用原有 `log.txt` 方式。

## 容器启动并发和分段耗时

`resources/configuration.yml` 中的 `services.container_start.concurrency` 控制固定拓扑节点、卫星和地面站的启动并发，默认 8，省略或为 0 时也使用 8，负数会在启动前报错。可以分别配置为 4、8、16 比较同一拓扑的耗时。这个值只作用于容器启动任务，链路使用下面的独立配置。

每个工作线程按顺序完成节点配置写入、Docker Create、Start、Inspect。失败后不再派发新的任务，等待已经执行的任务结束，再交由已有启动流程回滚；成功后才标记整个启动步骤完成。Etcd 和位置服务容器仍在其原有阶段单独启动。

默认 INFO 日志显示容器批次的节点数、实际并发数、总耗时，以及成功、失败和未执行的节点数。使用 `./cmd http_service --log-level debug` 可以查看逐节点分段记录：

```text
component:CONTAINER node:Router-1 stage:config_write elapsed_ms:... container operation completed
component:CONTAINER node:Router-1 stage:create       elapsed_ms:... container operation completed
component:CONTAINER node:Router-1 stage:start        elapsed_ms:... container operation completed
component:CONTAINER node:Router-1 stage:inspect      elapsed_ms:... container operation completed
```

这些是字段示意，不是实际测量结果。`config_write` 测量创建阶段实际发生的 `node_config.json` 编码和文件写入；没有这项写入的容器不会产生该记录，区块链证书和链配置的前置生成不计在这里。`create`、`start`、`inspect` 分别仅测量对应 Docker API 调用，不包括排队等待。失败操作在 WARN 级别记录节点、阶段、耗时和错误。

`start` 返回仅表示 Docker 启动调用完成，不代表 FRR、链节点或传输控制服务已经就绪。并发任务的分段耗时不能直接相加作为批次墙钟时间；比较整体启动速度应看批次 `elapsed`。

## 链路启动并发和分段耗时

```yaml
services:
  link_setup:
    create_concurrency: 4
    namespace_concurrency: 4
    parameters_concurrency: 4
```

三个值分别限制启动阶段的 veth 创建、节点接口配置、链路参数配置；省略或为 0 时各用 4，负数会在启动前报错。4 是保守的初始值，并非测量出的最佳值。固定拓扑接入三类队列，星座接入初始 veth 创建和卫星接口配置；运行中的星地切换、延迟更新仍使用原有调度。

容器和链路共用有界队列实现，但并发配置和阶段独立。发生错误后停止派发，等待在途任务结束后返回；启动步骤只有在全部成功后才标记完成。星座中已创建的 veth 仍会逐条登记，供启动失败时清理。

INFO 日志按批次显示 `component:LINK`、`batch`、`items`、`concurrency`、`elapsed`、`completed`、`failed`、`skipped`。DEBUG 明细包含 `object`、`stage` 和 `elapsed_ms`：

- `veth_create`：一对 veth 的创建耗时，包含星座的清理登记。
- `namespace_setup`：一个节点的全部接口迁移、启用及 IPv4/IPv6 配置耗时。
- `link_parameters`：一条链路两端带宽/延迟配置耗时；无需设置参数时也可能有一条很短的记录。

阶段明细不包含排队时间；具体失败对象在 WARN 日志中显示。tc 的命名空间切换保持在线程绑定期间，恢复原命名空间后才解除线程绑定，并释放原命名空间句柄。

## 统一调度与清理重试

仅保留 `api/multithread.RunBounded`。调用者传入 `context.Context`、`Options{Concurrency, FailurePolicy}`，任务签名为 `func(context.Context, T) error`。

- `StopOnError`：用于创建、启动和链路初始化。首个任务失败后停止派发，允许已经进入执行的任务结束，全部工作线程退出后才返回错误并回滚。
- `ContinueOnError`：用于固定拓扑停止节点、删除节点和删除链路。单项错误不会中断剩余对象，按输入顺序汇总所有错误；生命周期取消或超时仍停止派发。

调度器把调用者的 context 传入任务，Docker Create、Start、Inspect、Stop、Remove 使用同一 context。发生单项错误只取消派发，不取消正在执行的 Docker 请求。现有无参启动阶段从 `context.Background()` 调用这些接口；本次没有增加页面取消启动入口。

```yaml
services:
  cleanup:
    container_concurrency: 8
    link_concurrency: 4
    timeout_seconds: 300
```

省略或为 0 时采用以上默认值；并发不能为负，超时范围为 1～86400 秒。固定拓扑的停止节点、删除节点、删除链路各有独立的阶段期限，Etcd 的停止与删除共用一个独立期限。这些 context 不继承 HTTP 请求，页面断开不会中断清理。超时不保证内核操作立即返回：无法中断的 netlink 调用仍需等待结束。

已不存在的容器或接口视为清理成功；权限、连接等其他错误会带上对象名称并保留。删除容器成功后清空 ID，失败则保留 ID；删除接口时只忽略明确的不存在错误。每个步骤全部成功才标记完成，失败重试时继续处理剩余资源。启动回滚失败也保留拓扑实例、客户端和配置，页面可通过停止操作重试清理。

INFO 的 `completed` 包含已经不存在、无需重复操作的资源；`failed` 表示执行失败，`skipped` 表示取消或遇错停止派发后未执行的对象。DEBUG 记录任务和操作明细，容器清理阶段为 `stop`、`remove`，链路清理阶段为 `veth_remove`。

查看终端报告的文件：

```bash
tail -f /absolute/path/to/task-YYYYMMDD-HHMMSS-ID.log
# 如果已发生分段，查看末段（再次截断时 tail -F 会继续跟踪）
tail -F /absolute/path/to/task-YYYYMMDD-HHMMSS-ID.log.1
```

## 本轮验证范围

只进行 Go 格式/语法、Shell 语法、差异和调用关系静态检查。
未执行编译、测试、服务启动或容器联调；轮询降噪、实时日志和轮转行为仍需运行环境验证。
