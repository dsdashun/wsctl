---
title: wsctl v1 迁移与首期施工计划（M1 至 M4）
summary: 第一阶段从 tools/ws.py 迁移至 wsctl Go CLI 的 M1-M4 拆解、基准样本快照、阶段准出门禁与退役清单
doc_type: plan
plan_status: active
created: 2026-12-02
updated: 2026-12-12
based_on:
  - docs/specs/01-architecture-and-contract.md
  - docs/specs/02-acceptance-spec.md
---

# wsctl v1 迁移与首期施工计划（M1 至 M4）

本文件记录 `wsctl` 首期从 `data-platform-workspace` 单文件脚本 `tools/ws.py` 迁移至独立 Go CLI 的阶段性施工拆解、基准样本快照与退役门禁。架构契约见 [架构设计与契约规范](../specs/01-architecture-and-contract.md)，长期测试标准见 [CLI 验收标准规范](../specs/02-acceptance-spec.md)。

---

## 一 施工目标与范围

1. **核心交付**：按 [架构设计与契约规范 §四](../specs/01-architecture-and-contract.md#四-go-工程架构与包边界) 实现 `wsctl` Go 1.25+ CLI，在保证与现有 `tools/ws.py` 业务语义完全对齐的前提下，消除单文件耦合、补齐精确行列号诊断与自动化测试。
2. **双场景验证**：一期除完全接管 `data-platform-workspace`（多方向团队仓全量模块）外，同步在单项目精简工作区（关闭 `team`/`portfolio`/`projects`）跑通闭环，验证配置驱动架构不回退为硬编码实现。
3. **非一期范围**：本计划完成后，`plan_status` 原地变更为 `completed` 并冻结留痕；后续新增 Schema v2 字段或新模块，另行在 `docs/plans/` 下开新计划文档，不修改本页历史记录。

---

## 二 对拍基准样本快照

首期 L3 对拍以 `data-platform-workspace` 作为基准样本，执行基准命令 `python3 tools/ws.py --check --today 2026-12-02` 获取的冻结基线数据如下：

| 指标项 | 2026-12-02 实测基线 |
|---|---|
| 人员条目（`team/people/*.yaml`） | 35 |
| 投入方向（`portfolio/*/status.md`） | 5 |
| 方向里程碑（`milestones`） | 6 |
| 客户项目（`projects/*/README.md`） | 4 |
| 决策与方向 ADR | 8 |
| 重点事项（`issues/ISS-NNNNN.md`） | 12 活跃 / 12 总计 |
| 可视化图源（`design/diagrams/*`） | 4 |
| 参考原文快照（`references/`） | 5 |
| 归档页（`archive/`） | 2 |
| 校验结果 | 0 条 `ERROR`，4 条 `WARN`（2 条方向里程碑逾期 + 2 条客户项目截止日逾期） |

---

## 三 四阶段施工拆解

### M1：核心骨架与 `check` 全量等价

- **交付包与命令**：初始化 `go.mod`（`cobra` + `yaml.v3`）、`cmd/wsctl`、`internal/config`（寻根、`schema_version`/`min_cli_version` 与模块依赖检查）、`internal/diag`（text/json 格式）、`internal/frontmatter`（`yaml.Node` 行列定位与裸日期校验）、`internal/model`、`internal/loader`（全部 8 类实体加载）、`internal/validator`（未分类文件、链接、变更记录、路径、行数、ADR 双向链），以及 `wsctl check`、`wsctl version`。
- **关键对齐**：在 `data-platform-workspace` 根目录放置如 [架构设计与契约规范 §2.5 示例 A](../specs/01-architecture-and-contract.md#示例-a团队多方向工作区对应现有团队仓全量能力) 的 `.ws.yaml`（暂不改团队仓 `AGENTS.md`），用 `wsctl check --today 2026-12-02` 与 `tools/ws.py --check --today 2026-12-02` 逐条对拍 4 条 `WARN` 与实体计数。

### M2：只读视图投影与 `export` 全量对拍

- **交付包与命令**：实现 `internal/renderer` 全部纯函数投影与仓外导出链接绝对化，装配 `wsctl index`、`status`、`overview`、`milestones`、`engagements`、`team`（含 `--csv`）、`decisions`、`weekly-draft`、`export`（含 `--check`）。
- **关键对齐**：在 `scripts/` 下落地自动化对拍脚本，完成 [CLI 验收标准规范 §3.3](../specs/02-acceptance-spec.md#33-l3真实工作区全量对拍规范parity-test) 所列 13 组命令的全量 diff 校验。

### M3：`issue` 写闭环与异质仓通用性验证

- **交付包与命令**：实现 `internal/mutate`（`issue new` / `issue log` 的有序 `yaml.Node` 序列化、内存回跑校验与原子落盘）、`internal/scaffold`（`//go:embed` 模板）及 `wsctl issue list|by-member|show|new|log`、`wsctl init --preset team|project`。
- **关键对齐**：跑通黑盒写路径回读测试及单项目精简工作区（`team: false`、`portfolio: false`、`projects: false`）端到端流程。

### M4：性能调优、多平台交付与旧脚本退役

- **交付内容**：补齐 `--verbose` 耗时诊断、冷启动基准校验、`CGO_ENABLED=0` 三平台构建脚本（`Makefile` / release script），并在 `data-platform-workspace` 启动双轨试用。

---

## 四 分阶段准出门禁表

| 里程碑 | 必须全部通过的准出门禁（对应 [CLI 验收标准规范 §二至 §三](../specs/02-acceptance-spec.md#二-五层验收金字塔总览)） | 未满足时的处理 |
|---|---|---|
| **M1** | L1 中 `config` / `frontmatter` / `loader` / `validator` 全规则表驱动单测通过（`go test -race ./...`）；L3 中 `check` 与 `check --strict` 对拍 0 ERROR 漏报/误报；L4 配置与版本门禁全通过 | 禁止进入 M2 视图开发 |
| **M2** | L1 中 `renderer` 单测全绿；L3 中序号 1 至 13 全部只读视图与 `export` 自动化对拍通过（仅含白名单内 3 类差异） | 禁止进入 M3 写路径开发 |
| **M3** | L2 四组 CLI 黑盒写路径闭环用例全绿；L4 单项目精简仓与故障注入用例全绿 | 禁止进入团队仓双轨试跑 |
| **M4** | L5 性能（冷启动 `< 100ms`）、`--format json` / `--verbose` 可调试性与三平台零 CGo 构建全绿；完成第五节退役清单全部勾选 | 继续保留 `tools/ws.py` 双轨兜底，不得提前删除 |

---

## 五 `tools/ws.py` 双轨试跑与退役清单

只有当 M1 至 M4 门禁全部通过后，才能按以下顺序执行 `data-platform-workspace` 的切换与旧脚本退役，严禁跳过双轨期大爆炸替换：

1. **双轨并行试跑（不少于 1 周）**：日常提交与周五严格检查同时跑 `wsctl check --strict` 与 `python3 tools/ws.py --check --strict`，确认连续一周 0 新增非白名单差异。
2. **团队仓契约切换**：在 `data-platform-workspace` 更新 `AGENTS.md`、`README.md`、`docs/schema.md`、`docs/常用场景操作指南.md` 与 CI 工作流，将调用入口正式从 `python3 tools/ws.py` 切至 `wsctl`。
3. **归档退役旧脚本**：确认无外部脚本仍直接调用 `tools/ws.py` 后移除或归档 `tools/ws.py`，并在本计划文件将 `plan_status` 更新为 `completed`。

---

## 六 技术验收实测记录（2026-12-02）

| 验收层级 | 实测命令 / 范围 | 实测结果 | 状态 |
|---|---|---|---|
| **L1 单元测试** | `make test`（`go test -count=1 -race ./...`） | `config`、`diag`、`frontmatter`、`loader`、`mutate`、`renderer`、`scaffold`、`validator` 全通过（0 竞态） | 通过 |
| **L2 黑盒闭环** | `e2e.TestL2BlackBoxWriteLoops`（真实编译二进制） | `issue new`/`show`/`log`/状态流转/原子拒绝、`export --out`/`--check` 与仓内拦截全通过 | 通过 |
| **L3 全量对拍** | `make parity`（13 组命令对拍 `data-platform-workspace`） | 13 组全部 `PASS`（4 条 WARN 与 14 个导出文件对齐，CSV 含 BOM 字节一致） | 通过 |
| **L4 异质与故障注入** | `e2e.TestL4HeterogeneousAndFaultInjection` | 单项目预设全流程、禁用模块退码 `2`、深层子目录寻根、版本门禁及损坏/只读注入全通过 | 通过 |
| **L5 性能与构建** | 10 次 `wsctl check` 计时、`--format json \| jq`、`--verbose`、三错行列抽检、`make build-all` | 首次 `41.2 ms`、中位 `41.1 ms`（`ws.py` 中位 `151.4 ms`）；JSON 与 `--verbose` 正常；三平台零 CGo 编译产物体积 `3.7M` 至 `4.0M` | 通过 |

当前已具备进入第五节第 1 步（`data-platform-workspace` 1 周双轨并行试跑）的全部技术前置条件，因此本计划保持 `plan_status: active`，暂不修改团队仓入口或移除 `tools/ws.py`。

2026-12-12 复核：内置 Layer 插件扩展保留无 `layers:` 的知识仓装配行为，13 组对拍已通过。第五节的双轨试跑、切换与退役条件继续适用。
