# Fabric 工作区目录

Fabric 相关内容统一位于与后端并列的 `fabric/`，目录名不再携带版本号：

```text
fabric/
├── go.mod                     # Fabric 节点模块
├── core/、orderer/、cmd/…      # 原 fabric-3.0.0 源码
├── bft-smart/、grpc/、zeusnet/  # 已有本地依赖和拓扑适配
├── fabric-protos/             # 原本实际参与构建的协议源码
│   └── bindings/go-apiv2/
└── fabric-samples/            # 完整样例目录，保留自己的 Git 仓库
    ├── test-network/
    ├── asset-transfer-secured-agreement/
    └── …
```

目录重组不升级或降级软件版本。Fabric 仍使用现有 3.0.0 源码及镜像标签，协议模块仍为 `github.com/hyperledger/fabric-protos-go-apiv2 v0.3.3`，通过 `go.mod` 的 `replace` 指向 `./fabric-protos/bindings/go-apiv2`。Go 模块名、导入路径和镜像版本不因宿主机目录更名而改变。

## 协议源码去重

迁移前，顶层和 Fabric 内各有一份 `fabric-protos-0.3.3`。排除 IDE 配置后，两份均有 130 个文件，只有 `bindings/go-apiv2/go.mod` 不同：正在使用的内置副本要求 Go 1.23.1，顶层副本要求 Go 1.17。

现保留构建原先使用的内置副本，改名为 `fabric/fabric-protos`；另一份完整保存在工作区 `.backup/fabric-directory-merge-20261115-214535/duplicate-fabric-protos/`，没有覆盖现有协议定义或生成代码。

## 后端与镜像入口

后端 `resources/configuration.yml` 的路径默认保持原 Ubuntu 部署根目录：

```yaml
paths:
  fabric_project_dir: /home/zhf/Projects/emulator/fabric
  fabric_samples_dir: /home/zhf/Projects/emulator/fabric/fabric-samples
  fabric_network_dir: /home/zhf/Projects/emulator/fabric/fabric-samples/test-network
```

在其他主机部署时调整这三个绝对路径。配置生成、节点挂载及 Gateway 压测证书读取使用同一份 `fabric_network_dir`，压测不再使用代码中写死的旧证书目录。

`images/build.sh` 默认以同级 `fabric/` 为上下文，检查节点源码和本地协议模块是否齐全；`.dockerignore` 排除 `fabric-samples/`，避免把样例、证书和运行数据复制进节点镜像构建层。原来的 `./cmd images -i fabric-peer -o build` 和 `fabric-orderer` 入口不变。

## Git 与上传

此次整合的是目录，不合并仓库历史。`fabric/.git` 和 `fabric/fabric-samples/.git` 均保留，原来的暂存与未提交改动没有重置。父仓库忽略 `fabric-samples/`，避免误提交为一个没有配置的 Git 子模块。

- 用 Git 同步时，Fabric 与 samples 仍需各自提交、推送；仅推送 Fabric 仓库不会包含 samples。Fabric 仓库应包含新的 `fabric-protos/` 目录和更新后的 `go.mod`。
- 用 CLion/GoLand/SFTP 同步时，可以上传整个 `fabric/` 目录，排除构建缓存及旧实验数据。样例和协议项目的现有 IDE 部署映射已同步为新子目录。
- 部署前先结束使用旧目录的拓扑，上传对应的后端修改并重新编译后端，再创建新拓扑。已有容器挂载仍指向旧宿主机路径。

本次只完成目录迁移、引用更新及静态检查，没有编译、测试、启动服务、连接容器或上传到服务器。迁移文件摘要、原改动及重复协议副本位于上述备份目录。
