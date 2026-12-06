# 星座 etcd 写入

星座启动依次显示“启动 Etcd 服务”“等待 Etcd 就绪”“写入 Etcd”。就绪检查使用线性一致性读取，不创建额外 key，最多等待 30 秒；实际初始化写入另有 30 秒超时。启动日志分别记录各步骤耗时，以及初始化数据的记录数、事务批次数、编码准备和写入耗时。

在 `resources/configuration.yml` 中调整：

```yaml
services:
  etcd:
    write_batch:
      max_ops: 64
      max_bytes: 524288
      concurrency: 4
```

三个参数省略或为 0 时使用上述默认值。`max_ops` 允许 1～128，`max_bytes` 允许 1024～1048576，`concurrency` 允许 1～16。每条普通 Put 的 key/value 字节数额外预留 32 字节用于 protobuf 编码，避免仅按记录数分批而超过请求大小限制。单条超出预算或出现重复 key 时，在发送任何批次前报错。

Go 启动写入和 Python 运行时卫星位置写入共用这组配置。创建位置服务容器时，后端通过 `ETCD_WRITE_BATCH_MAX_OPS`、`ETCD_WRITE_BATCH_MAX_BYTES`、`ETCD_WRITE_BATCH_CONCURRENCY` 传入；单独运行 Python 时也可设置这三个环境变量。

每个事务内部原子提交，不同批次之间不保证原子性或提交顺序。初始化数据全部提交后才启动位置服务和监听器；运行时全部卫星 protobuf 数据提交成功后，才写原有的整帧位置 JSON key。任意批次失败都会向调用方报错，并等待在途请求结束，不会发布这一轮整帧位置。Python 单次 RPC 的超时为 10 秒；批次耗时以 DEBUG 日志记录，默认不逐帧刷屏。

保留全部现有 key、protobuf 字段和整帧 JSON 格式。星地链路通知反复写 `/1` 或 `/-1`，这些值用于传递事件，仍按原顺序逐条提交，不能合并去重或并发发送。位置更新循环的休眠语义保持不变：每轮计算和写入完成后再等待配置的间隔。

修改 Go 后端需要重新构建并重启后端；修改 Python 文件需要重建 `realtime_position` 镜像并重新启动星座，已有容器不会自动加载新的代码。

接口参考：[etcd 3.5 配置限制](https://etcd.io/docs/v3.5/op-guide/configuration/)、[python-etcd3 0.12.0 客户端实现](https://github.com/kragniz/python-etcd3/blob/v0.12.0/etcd3/client.py)。
