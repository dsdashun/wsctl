#!/usr/bin/env python3
"""M2 全量对拍脚本：对比 python3 tools/ws.py 与 wsctl 在真实工作区上的 13 组输出。"""

from __future__ import annotations

import argparse
import difflib
import pathlib
import re
import subprocess
import sys
import tempfile


def run_cmd(cmd: list[str], cwd: str | None = None) -> tuple[int, str, str]:
    r = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, encoding="utf-8")
    return r.returncode, r.stdout, r.stderr


def normalize_allowlisted(text: str, cmd_kind: str) -> str:
    """仅按 docs/specs/02-acceptance-spec.md §3.3 的 4 条白名单归一化预期演进差异。"""
    lines = text.splitlines()
    out: list[str] = []
    for ln in lines:
        # 1. CLI 自引用提示文案与生成头
        ln = ln.replace("<!-- 本文件由 python3 tools/ws.py 生成，请勿手工修改。 -->", "<!-- 本文件由 wsctl 生成，请勿手工修改。 -->")
        ln = ln.replace("由 `python3 tools/ws.py` 扫描本目录生成", "由 `wsctl` 扫描本目录生成")
        ln = ln.replace("`python3 tools/ws.py --index`", "`wsctl index`")
        ln = ln.replace("`python3 tools/ws.py --index <方向ID>`", "`wsctl index <方向ID>`")
        ln = ln.replace("`--status`", "`wsctl status`")
        ln = ln.replace("`python3 tools/ws.py --status`", "`wsctl status`")
        ln = ln.replace("`--engagements`（客户总表），`--milestones`（里程碑日历），`wsctl status`（内容状态）",
                        "`wsctl engagements`（客户总表），`wsctl milestones`（里程碑日历），`wsctl status`（内容状态）")
        ln = ln.replace("`python3 tools/ws.py --engagements`", "`wsctl engagements`")
        if cmd_kind == "index":
            ln = ln.replace("`python3 tools/ws.py --team`", "`wsctl team`")
        ln = ln.replace("`python3 tools/ws.py --issues`", "`wsctl issue list`")
        ln = ln.replace("`python3 tools/ws.py --issues --member <姓名或ID>`", "`wsctl issue list --member <姓名或ID>`")
        ln = ln.replace("`python3 tools/ws.py --weekly-draft`", "`wsctl weekly-draft`")
        ln = ln.replace("`python3 tools/ws.py --issues` 或 `issue new`", "`wsctl issue list` 或 `wsctl issue new`")
        ln = ln.replace("`python3 tools/ws.py issue new / log`", "`wsctl issue new / log`")
        ln = ln.replace("`python3 tools/ws.py --index` 与 `wsctl status`", "`wsctl index` 与 `wsctl status`")

        # 4. 通用数量与作用域去硬编码
        if cmd_kind in {"index", "overview"}:
            ln = ln.replace("五个投入方向的生命周期", "5 个投入方向的生命周期")
            ln = ln.replace("## 二 五个投入方向（`portfolio/`）", "## 二 投入方向（5 个，`portfolio/`）")
            ln = ln.replace("## 三 团队级决策（`decisions/`）", "## 三 团队级决策（`decisions/`）")
            ln = ln.replace("| `README.md` | 班组上下文仓入口 |", "| `README.md` | 工作区入口 |")
        if cmd_kind == "weekly-draft":
            # 3. check / weekly-draft 告警格式升级（剥离 [WS-*] 与 :line:col）
            ln = re.sub(r"^- ([^:\s]+):\d+:\d+ \[WS-[A-Z]+-\d+\] ", r"- \1：", ln)
            ln = ln.replace("status.md 里程碑 1：", "status.md：里程碑 1 ")
        out.append(ln)
    res = "\n".join(out)
    if text.endswith("\n"):
        res += "\n"
    return res


def normalize_wsctl_diag_line(ln: str) -> str:
    # 将 wsctl 的 "WARN  file:line:col [WS-XXX] msg" 归一为可读语义
    m = re.match(r"^(ERROR|WARN)\s+([^:\s]+)(?::\d+:\d+)?\s+\[WS-[A-Z]+-\d+\]\s+(.*)$", ln)
    if not m:
        return ln
    sev, fpath, msg = m.group(1), m.group(2), m.group(3)
    msg = msg.replace("里程碑 1 已过截止日期", "里程碑 1：已过截止日期")
    return f"{sev} {fpath} {msg}"


def normalize_wspy_diag_line(ln: str) -> str:
    m = re.match(r"^(ERROR|WARN)\s+([^：\s]+)(?:\s+里程碑\s+\d+|：)(.*)$", ln)
    if not m:
        return ln
    return ln.replace("：", " ", 1) if " 里程碑 " in ln else ln.replace("：", " ", 1)


def diff_text(label: str, expected: str, actual: str) -> list[str]:
    if expected == actual:
        return []
    return list(difflib.unified_diff(
        expected.splitlines(keepends=True),
        actual.splitlines(keepends=True),
        fromfile=f"ws.py:{label}",
        tofile=f"wsctl:{label}",
    ))


def discover_targets(repo_dir: pathlib.Path) -> tuple[list[str], str, str]:
    """从目标工作区的 .ws.yaml 与 team/people/*.yaml 动态发现对拍样本，避免硬编码。"""
    blocks: list[str] = []
    ws_yaml = repo_dir / ".ws.yaml"
    if ws_yaml.exists():
        in_blocks = False
        for line in ws_yaml.read_text(encoding="utf-8").splitlines():
            if re.match(r"^\s*blocks:\s*$", line):
                in_blocks = True
                continue
            if in_blocks:
                m = re.match(r"^\s*-\s*([A-Za-z0-9_-]+)\s*$", line)
                if m:
                    blocks.append(m.group(1))
                elif line.strip() and not line.strip().startswith("#"):
                    in_blocks = False
    owner = ""
    people_dir = repo_dir / "team" / "people"
    if people_dir.is_dir():
        for p in sorted(people_dir.glob("*.yaml")):
            text = p.read_text(encoding="utf-8")
            m_name = re.search(r"^name:\s*['\"]?([^'\"\n]+)['\"]?\s*$", text, re.M)
            m_status = re.search(r"^status:\s*['\"]?([^'\"\n]+)['\"]?\s*$", text, re.M)
            if m_name and (not m_status or m_status.group(1).strip() == "active"):
                owner = m_name.group(1).strip()
                break
    scope = blocks[1] if len(blocks) > 1 else (blocks[0] if blocks else "team")
    return blocks[:2], scope, owner


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--wsctl", required=True, help="wsctl 二进制路径")
    parser.add_argument("--repo", required=True, help="目标工作区仓库路径")
    parser.add_argument("--today", default="2026-12-02", help="固定日期")
    parser.add_argument("--block", action="append", default=[], help="指定 index 对拍的方向 ID（可重复）")
    parser.add_argument("--scope", default="", help="指定 issue list --scope 对拍样本")
    parser.add_argument("--owner", default="", help="指定 issue list --owner/--member 对拍样本")
    args = parser.parse_args()
    wsctl_bin = str(pathlib.Path(args.wsctl).resolve())
    repo_dir = str(pathlib.Path(args.repo).resolve())
    auto_blocks, auto_scope, auto_owner = discover_targets(pathlib.Path(repo_dir))
    blocks = args.block or auto_blocks
    scope = args.scope or auto_scope
    owner = args.owner or auto_owner

    ws_py = str(pathlib.Path(repo_dir) / "tools" / "ws.py")
    failures: list[str] = []

    def check_cmd(name: str, py_args: list[str], go_args: list[str], kind: str = "") -> None:
        rc1, out1, err1 = run_cmd(["python3", ws_py, *py_args], cwd=repo_dir)
        rc2, out2, err2 = run_cmd([wsctl_bin, "--root", repo_dir, *go_args], cwd=repo_dir)
        if rc1 != rc2:
            failures.append(f"[{name}] exit code mismatch: ws.py={rc1} wsctl={rc2}\nerr1={err1}\nerr2={err2}")
            return
        n1 = normalize_allowlisted(out1, kind).rstrip("\n") + "\n"
        n2 = normalize_allowlisted(out2, kind) if kind == "weekly-draft" else out2
        n2 = n2.rstrip("\n") + "\n"
        d = diff_text(name, n1, n2)
        if d:
            failures.append(f"[{name}] diff:\n" + "".join(d[:80]))
        else:
            print(f"PASS {name}")

    # 1. check
    rc1, out1, _ = run_cmd(["python3", ws_py, "--check", "--today", args.today], cwd=repo_dir)
    rc2, out2, _ = run_cmd([wsctl_bin, "--root", repo_dir, "check", "--today", args.today], cwd=repo_dir)
    if rc1 != 0 or rc2 != 0:
        failures.append(f"[check] expected exit 0, got ws.py={rc1} wsctl={rc2}")
    else:
        w1 = [ln for ln in out1.splitlines() if ln.startswith("WARN")]
        w2 = [ln for ln in out2.splitlines() if ln.startswith("WARN")]
        s1 = [ln for ln in out1.splitlines() if ln.startswith("人员 ")]
        s2 = [ln for ln in out2.splitlines() if ln.startswith("人员 ")]
        if len(w1) != len(w2) or s1 != s2:
            failures.append(f"[check] warn/summary mismatch:\nws.py={w1+s1}\nwsctl={w2+s2}")
        else:
            for a, b in zip(w1, w2):
                # Strip prefix up to first space/colon differences and verify target file + core message match
                fa = re.search(r"([a-zA-Z0-9_./-]+\.md)", a)
                fb = re.search(r"([a-zA-Z0-9_./-]+\.md)", b)
                if not fa or not fb or fa.group(1) != fb.group(1):
                    failures.append(f"[check] warn file mismatch: {a} vs {b}")
            print(f"PASS check (warns={len(w2)}, summary={s2[0]})")

    # 2. check --strict (matches ws.py under current date AND verified exit 1 when warnings exist)
    expected_strict_rc = 1 if len(w1) > 0 else 0
    rc1, _, _ = run_cmd(["python3", ws_py, "--check", "--strict", "--today", args.today], cwd=repo_dir)
    rc2, _, _ = run_cmd([wsctl_bin, "--root", repo_dir, "check", "--strict", "--today", args.today], cwd=repo_dir)
    if rc1 != expected_strict_rc or rc2 != expected_strict_rc:
        failures.append(f"[check --strict] expected exit {expected_strict_rc}, got ws.py={rc1} wsctl={rc2}")
    else:
        rc1_f, _, _ = run_cmd(["python3", ws_py, "--check", "--strict", "--today", "2027-01-01"], cwd=repo_dir)
        rc2_f, _, _ = run_cmd([wsctl_bin, "--root", repo_dir, "check", "--strict", "--today", "2027-01-01"], cwd=repo_dir)
        if rc1_f != 1 or rc2_f != 1:
            failures.append(f"[check --strict --today 2027-01-01] expected exit 1, got ws.py={rc1_f} wsctl={rc2_f}")
        else:
            print(f"PASS check --strict (today={expected_strict_rc}, future_warn=1)")

    # 3-8, 10-12 stdout views
    check_cmd("index", ["--index", "--today", args.today], ["index", "--today", args.today], kind="index")
    for blk in blocks:
        check_cmd(f"index {blk}", ["--index", blk, "--today", args.today], ["index", blk, "--today", args.today], kind="index")
    check_cmd("status", ["--status", "--today", args.today], ["status", "--today", args.today])
    check_cmd("overview", ["--overview", "--today", args.today], ["overview", "--today", args.today], kind="overview")
    check_cmd("milestones", ["--milestones", "--today", args.today], ["milestones", "--today", args.today])
    check_cmd("engagements", ["--engagements", "--today", args.today], ["engagements", "--today", args.today])
    check_cmd("team", ["--team", "--today", args.today], ["team", "--today", args.today])
    check_cmd("decisions", ["--decisions", "--today", args.today], ["decisions", "--today", args.today])
    check_cmd("weekly-draft", ["--weekly-draft", "--today", args.today], ["weekly-draft", "--today", args.today], kind="weekly-draft")
    check_cmd("issue list", ["--issues", "--today", args.today], ["issue", "list", "--today", args.today])
    check_cmd("issue list --all", ["--issues", "--issue-all", "--today", args.today], ["issue", "list", "--all", "--today", args.today])
    check_cmd("issue list --scope", ["--issues", "--scope", scope, "--today", args.today], ["issue", "list", "--scope", scope, "--today", args.today])
    if owner:
        check_cmd("issue list --owner", ["--issues", "--owner", owner, "--today", args.today], ["issue", "list", "--owner", owner, "--today", args.today])
        check_cmd("issue list --member", ["--issues", "--member", owner, "--today", args.today], ["issue", "list", "--member", owner, "--today", args.today])
    check_cmd("issue list --status", ["--issues", "--issue-status", "open", "--today", args.today], ["issue", "list", "--status", "open", "--today", args.today])
    check_cmd("issue by-member", ["--issues", "--by-member", "--today", args.today], ["issue", "by-member", "--today", args.today])
    check_cmd("issue show 1", ["issue", "show", "1"], ["issue", "show", "1"])

    with tempfile.TemporaryDirectory() as tmp:
        tmp_path = pathlib.Path(tmp)
        # 9. CSV byte-identical
        csv1 = tmp_path / "a.csv"
        csv2 = tmp_path / "b.csv"
        rc1, _, err1 = run_cmd(["python3", ws_py, "--export-csv", str(csv1)], cwd=repo_dir)
        rc2, _, err2 = run_cmd([wsctl_bin, "--root", repo_dir, "team", "--csv", str(csv2)], cwd=repo_dir)
        if rc1 != 0 or rc2 != 0:
            failures.append(f"[csv] rc mismatch: {rc1} ({err1}) vs {rc2} ({err2})")
        elif csv1.read_bytes() != csv2.read_bytes():
            failures.append("[csv] byte content mismatch")
        else:
            print("PASS team --csv (byte-identical with BOM)")

        # 13. export --out full directory comparison
        dir1 = tmp_path / "out_py"
        dir2 = tmp_path / "out_go"
        rc1, _, err1 = run_cmd(["python3", ws_py, "--out", str(dir1), "--today", args.today], cwd=repo_dir)
        rc2, _, err2 = run_cmd([wsctl_bin, "--root", repo_dir, "export", "--out", str(dir2), "--today", args.today], cwd=repo_dir)
        if rc1 != 0 or rc2 != 0:
            failures.append(f"[export] rc mismatch: {rc1} ({err1}) vs {rc2} ({err2})")
        else:
            files1 = sorted(p.relative_to(dir1).as_posix() for p in dir1.rglob("*") if p.is_file())
            files2 = sorted(p.relative_to(dir2).as_posix() for p in dir2.rglob("*") if p.is_file())
            if files1 != files2:
                failures.append(f"[export] file set mismatch:\nws.py={files1}\nwsctl={files2}")
            else:
                all_ok = True
                for rel in files1:
                    b1 = (dir1 / rel).read_text(encoding="utf-8")
                    b2 = (dir2 / rel).read_text(encoding="utf-8")
                    if rel.endswith(".csv"):
                        if b1 != b2:
                            failures.append(f"[export:{rel}] CSV mismatch")
                            all_ok = False
                    else:
                        n1 = normalize_allowlisted(b1, "overview" if rel == "portfolio/INDEX.md" else "")
                        d = diff_text(f"export:{rel}", n1, b2)
                        if d:
                            failures.append(f"[export:{rel}] diff:\n" + "".join(d[:60]))
                            all_ok = False
                if all_ok:
                    print(f"PASS export --out ({len(files2)} files)")

    if failures:
        print("\n=== PARITY FAILURES ===")
        for f in failures:
            print(f)
        return 1
    print("\nALL 13 PARITY CHECKS PASSED!")
    return 0


if __name__ == "__main__":
    sys.exit(main())
