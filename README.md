# wsctl

基于 Git 的 Markdown + YAML 结构化工作区管理 CLI（Go 实现），用于替代单文件 `tools/ws.py`，在保持零数据库、纯文本单一事实源（SSOT）的前提下，提供可调试、可测试、通过 `.ws.yaml` 驱动的跨工作区复用能力。

> **当前阶段**：M1 至 M4 Go 实现与 L1 至 L5 技术验收门禁已全部通过，当前处于 `data-platform-workspace` 双轨并行试跑期（保留 `tools/ws.py` 兜底观察）。

## 文档索引

| 文档 | 类别 | 用途 |
|---|---|---|
| [AGENTS.md](AGENTS.md) | 入口契约 | 本仓 Coding Agent 必读顺序、文档分层引用约定与工程不变量 |
| [docs/specs/01-architecture-and-contract.md](docs/specs/01-architecture-and-contract.md) | 持久契约 | 架构设计、`.ws.yaml` 契约（Schema v1）、`WS-*` 规则码、Go 包边界与 CLI 契约 |
| [docs/specs/02-acceptance-spec.md](docs/specs/02-acceptance-spec.md) | 持久契约 | 五层验收金字塔、全量对拍规范、异质仓用例与性能/可调试性门槛 |
| [docs/adr/README.md](docs/adr/README.md) | 架构决策 | 架构演进决策记录（ADR）规范与历史决策索引 |
| [docs/plans/](docs/plans/) | 阶段计划 | 按日期归档的一次性阶段施工计划（按需查阅，收口后冻结留痕） |

## 命令树

所有功能统一收口为 Cobra 子命令，通过仓库根目录 `.ws.yaml` 控制模块开关与枚举字典：

| 命令 | 用途 |
|---|---|
| `wsctl check` | 全仓源数据与跨文件门禁校验（只读） |
| `wsctl index [block]` | 实时投影全仓或指定方向的文件地图 |
| `wsctl status` | 输出内容状态、草稿清单、复核排期与活跃事项摘要 |
| `wsctl overview` | 输出投入方向总览（需开启 `portfolio`） |
| `wsctl milestones` | 输出方向里程碑与客户节点日历 |
| `wsctl engagements` | 输出跨方向客户项目总表（需开启 `projects`） |
| `wsctl team [--csv <仓外路径>]` | 输出人员视图或导出 UTF-8 BOM CSV（需开启 `team`） |
| `wsctl decisions` | 输出根级决策与方向级 ADR 总索引（需开启 `decisions`） |
| `wsctl weekly-draft` | 汇总近期进展与逾期提醒，输出周报底稿 |
| `wsctl export --out <仓外目录> [--check]` | 导出全部静态视图与 CSV 到仓库外目录 |
| `wsctl issue <list\|by-member\|show\|new\|log>` | 查询、创建与追加本地重点事项（`issues/ISS-NNNNN.md`） |
| `wsctl init [--preset team\|project]` | 初始化 `.ws.yaml` 与最小工作区目录骨架 |
| `wsctl schema [entity]` | 查看或导出内置实体 JSON Schema（可结合 `.ws.yaml` 动态枚举） |
| `wsctl version` | 输出 CLI 版本与支持的 `.ws.yaml` `schema_version` |
