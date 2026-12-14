# wsctl

基于 Git 的 Markdown + YAML 结构化仓库文档与工作区治理 CLI（Go 实现）。在保持零数据库、纯文本单一事实源（SSOT）的前提下，通过 `.ws.yaml` 装配内置标准 Layer 插件（`specs`、`adr`、`runbooks`、`plans`、`archive`）或开关管理模块，统一覆盖团队/项目知识工作区与工程代码仓的文档校验、防漂移与实时索引投影。

> **当前阶段**：v0.3 上下文感知动态菜单与五层统一只读子命令（[ADR-0003](docs/adr/0003-context-aware-cli-and-unified-layer-commands.md)）已完成并落地，支持按 `.ws.yaml` 自动裁剪三组命令菜单与统一 `list`/`show` 检视；`wsctl` 自身以 `specs`、`adr`、`plans` 三层自举运行。

## 文档索引

本仓文档由根目录 [.ws.yaml](.ws.yaml) 装配 `specs`、`adr`、`plans` 三层自举治理；运行 `wsctl index`、`wsctl status`、`wsctl adr`、`wsctl plans` 实时查看全仓索引、ADR 与活跃计划，运行 `wsctl check --strict`（或 `make check-docs`）执行文档门禁。

| 文档 | 类别 | 用途 |
|---|---|---|
| [AGENTS.md](AGENTS.md) | 入口契约 | 本仓 Coding Agent 必读顺序、文档分层引用约定与工程不变量 |
| [docs/specs/01-architecture-and-contract.md](docs/specs/01-architecture-and-contract.md) | 持久契约 | 架构设计、`.ws.yaml` 契约（Schema v1）、`WS-*` 规则码、Go 包边界与 CLI 契约 |
| [docs/specs/02-acceptance-spec.md](docs/specs/02-acceptance-spec.md) | 持久契约 | 五层验收金字塔、全量对拍规范、异质仓用例与性能/可调试性门槛 |
| [docs/adr/README.md](docs/adr/README.md) | 架构决策 | 架构演进决策记录（ADR）规范与触发条件（实时索引运行 `wsctl adr`） |
| [docs/plans/](docs/plans/) | 阶段计划 | 按日期归档的一次性阶段施工计划（实时清单运行 `wsctl plans --all`） |

## 命令树

CLI 按当前目录 `.ws.yaml` 自动裁剪并分为三组展示（`wsctl --help` 仅呈现本仓真正启用的领域命令；未启用命令隐藏但调用仍返回 `WS-CFG-004` 退出码 `2`，详见 [ADR-0003](docs/adr/0003-context-aware-cli-and-unified-layer-commands.md)）：

| 分组 | 命令 | 用途 |
|---|---|---|
| **工作区通用** | `wsctl check` | 全仓源数据与跨层/跨文件门禁校验（只读） |
| **工作区通用** | `wsctl index [block\|layer]` | 实时投影全仓、指定方向（`portfolio`）或指定 Layer 的全景文件地图 |
| **工作区通用** | `wsctl status` | 输出全仓健康态势：活跃计划、契约漂移告警、草稿、未定稿 ADR 与复核排期 |
| **工作区通用** | `wsctl export --out <仓外目录> [--check]` | 导出全部静态视图与适用 CSV 到仓库外目录 |
| **标准 Layer** | `wsctl specs [list\|show <target>]` | 浏览、按状态/关键词筛选规范文档或检视单篇元数据与上下游依赖（挂载 `specs`） |
| **标准 Layer** | `wsctl adr [list\|show <target>]` | 浏览 ADR 总索引与取代关系或按编号检视单篇 ADR（挂载 `adr`，兼容 `decisions`） |
| **标准 Layer** | `wsctl runbooks [list\|show <target>]` | 浏览、筛选运行手册或检视单篇元数据与上下游依赖（挂载 `runbooks`） |
| **标准 Layer** | `wsctl plans [list\|show <target>]` | 列出施工计划与契约漂移（默认活跃/提议，`--all` 含收口态）或检视单篇（挂载 `plans`） |
| **标准 Layer** | `wsctl archive [list\|show <target>]` | 浏览、筛选或检视归档历史文档（挂载 `archive`） |
| **知识仓模块** | `wsctl overview` / `milestones` / `engagements` / `team` / `decisions` / `weekly-draft` | 多方向总览、里程碑、客户项目、人员视图、决策索引与周报底稿（按 `.ws.yaml` `modules:` 显现） |
| **知识仓/混搭** | `wsctl issue <list\|by-member\|show\|new\|log>` | 查询、创建与追加本地重点事项（`issues/ISS-NNNNN.md`，开启 `modules.issues` 时显现） |
| **工具与初始化** | `wsctl init [--preset team\|project\|repo]` | 初始化 `.ws.yaml` 与最小工作区或代码仓目录骨架 |
| **工具与初始化** | `wsctl schema [entity]` | 查看或导出内置实体 JSON Schema（8 份知识仓 + 4 份代码仓 Layer） |
| **工具与初始化** | `wsctl version` | 输出 CLI 版本与支持的 `.ws.yaml` `schema_version` |

## 安装与跨平台发行版

- **GitHub Releases 静态二进制（零依赖，推荐下游仓库按需下载）**：推送 `v*` tag 后由 [.github/workflows/release.yml](.github/workflows/release.yml) 自动构建并发布五平台纯静态产物（`CGO_ENABLED=0`）与 `checksums.txt`：
  - `wsctl-linux-amd64`、`wsctl-linux-arm64`
  - `wsctl-darwin-arm64`、`wsctl-darwin-amd64`
  - `wsctl-windows-amd64.exe`
  - `checksums.txt`（标准 `sha256sum` 基名清单，用于下载后 SHA-256 校验）
- **源码安装**：`go install github.com/dsdashun/wsctl/cmd/wsctl@v0.2.0`，或克隆后执行 `make install`；本地批量构建五平台产物与校验清单执行 `make build-all`。
