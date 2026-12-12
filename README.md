# wsctl

基于 Git 的 Markdown + YAML 结构化仓库文档与工作区治理 CLI（Go 实现）。在保持零数据库、纯文本单一事实源（SSOT）的前提下，通过 `.ws.yaml` 装配内置标准 Layer 插件（`specs`、`adr`、`runbooks`、`plans`、`archive`）或开关管理模块，统一覆盖团队/项目知识工作区与工程代码仓的文档校验、防漂移与实时索引投影。

> **当前阶段**：v1（M1 至 M4 与内置 JSON Schema 引擎）已完成并处于 `data-platform-workspace` 双轨并行试跑期；v0.2 已实现内置标准 Layer 插件，`wsctl` 自身以 `specs`、`adr`、`plans` 三层运行。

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

所有功能统一收口为 Cobra 子命令，通过仓库根目录 `.ws.yaml` 装配内置标准 Layer 或控制模块开关与枚举字典：

| 命令 | 用途 |
|---|---|
| `wsctl check` | 全仓源数据与跨层/跨文件门禁校验（只读） |
| `wsctl index [block\|layer]` | 实时投影全仓、指定方向（`portfolio`）或指定 Layer（`specs`/`adr`/`runbooks`/`plans`/`archive`）的文件地图 |
| `wsctl status` | 输出内容状态、活跃事项/计划、契约漂移告警、草稿清单与复核排期摘要 |
| `wsctl overview` | 输出投入方向总览（需开启 `portfolio`） |
| `wsctl milestones` | 输出方向里程碑与客户节点日历（需开启 `portfolio`） |
| `wsctl engagements` | 输出跨方向客户项目总表（需开启 `projects`） |
| `wsctl team [--csv <仓外路径>]` | 输出人员视图或导出 UTF-8 BOM CSV（需开启 `team`） |
| `wsctl decisions` / `wsctl adr` | 输出决策与 ADR 总索引（需开启 `decisions` 模块或挂载 `adr` Layer） |
| `wsctl plans [--all]` | 输出施工计划与契约漂移清单（需挂载 `plans` Layer） |
| `wsctl weekly-draft` | 汇总近期进展与逾期提醒，输出周报底稿（知识工作区） |
| `wsctl export --out <仓外目录> [--check]` | 导出全部静态视图与 CSV 到仓库外目录 |
| `wsctl issue <list\|by-member\|show\|new\|log>` | 查询、创建与追加本地重点事项（`issues/ISS-NNNNN.md`） |
| `wsctl init [--preset team\|project\|repo]` | 初始化 `.ws.yaml` 与最小工作区或代码仓目录骨架 |
| `wsctl schema [entity]` | 查看或导出内置实体 JSON Schema（8 份知识仓 + 4 份代码仓 Layer，可结合 `.ws.yaml` 动态枚举） |
| `wsctl version` | 输出 CLI 版本与支持的 `.ws.yaml` `schema_version` |

## 安装与跨平台发行版

- **GitHub Releases 静态二进制（零依赖，推荐下游仓库按需下载）**：推送 `v*` tag 后由 [.github/workflows/release.yml](.github/workflows/release.yml) 自动构建并发布五平台纯静态产物（`CGO_ENABLED=0`）与 `checksums.txt`：
  - `wsctl-linux-amd64`、`wsctl-linux-arm64`
  - `wsctl-darwin-arm64`、`wsctl-darwin-amd64`
  - `wsctl-windows-amd64.exe`
  - `checksums.txt`（标准 `sha256sum` 基名清单，用于下载后 SHA-256 校验）
- **源码安装**：`go install github.com/dsdashun/wsctl/cmd/wsctl@v0.2.0`，或克隆后执行 `make install`；本地批量构建五平台产物与校验清单执行 `make build-all`。
