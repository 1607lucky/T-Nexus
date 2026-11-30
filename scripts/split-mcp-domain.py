#!/usr/bin/env python3
"""
把 mcp 包内某域的 *.go 迁到子包：
  - package mcp → package <name>
  - func (s *Service) → func (c *Client)
  - 替换常用辅助函数到 storekit / policy
  - 在 mcp 生成薄门面 *_facade.go

用法：
  python3 scripts/split-mcp-domain.py s3 's3*.go' --skip 'tools_s3.go'
"""
from __future__ import annotations

import argparse
import re
import shutil
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
MCP = ROOT / "mcp"

REPLACERS = [
    (r"\bhomeDir\s*\(", "storekit.HomeDir("),
    (r"\bmustHome\s*\(", "storekit.MustHome("),
    (r"\bjoin\s*\(", "storekit.Join("),
    (r"\bwriteFileAtomic\s*\(", "storekit.WriteFileAtomic("),
    (r"\bwrapErr\s*\(", "storekit.WrapErr("),
    (r"\bclip\s*\(", "storekit.Clip("),
    (r"\bexpandHomePath\s*\(", "storekit.ExpandHome("),
    (r"\bhumanBytes\s*\(", "storekit.HumanBytes("),
    (r"\bisDangerousLocalTarget\s*\(", "storekit.DangerousLocalTarget("),
    (r"\blistLocalFiles\s*\(", "storekit.ListLocalFiles("),
    (r"\bcountLocalFiles\s*\(", "storekit.CountLocalFiles("),
    (r"\bpipelineTransferMaxFiles\b", "storekit.TransferMaxFiles"),
    (r"\bpipelineTransferMaxBytes\b", "storekit.TransferMaxBytes"),
    (r"\bs3File\b", "storekit.S3File"),
    (r"\bpathBlocked\s*\(", "policy.PathBlocked("),
]


def ensure_imports(src: str, need_storekit: bool, need_policy: bool) -> str:
    if "package " not in src:
        return src
    lines = src.splitlines(keepends=True)
    # find package line
    pkg_i = next(i for i, l in enumerate(lines) if l.startswith("package "))
    # already has import block?
    has_import = any(l.startswith("import ") or l.startswith("import(") for l in lines)
    inject = []
    if need_storekit and "TNexus/mcp/storekit" not in src:
        inject.append('\t"TNexus/mcp/storekit"\n')
    if need_policy and "TNexus/mcp/policy" not in src:
        inject.append('\t"TNexus/mcp/policy"\n')
    if not inject:
        return src

    # find end of import section to insert
    text = "".join(lines)
    if "import (" in text:
        # insert before closing paren of first import block
        out = []
        in_imp = False
        done = False
        for l in lines:
            if not done and l.startswith("import ("):
                in_imp = True
                out.append(l)
                continue
            if in_imp and l.strip() == ")":
                out.extend(inject)
                out.append(l)
                in_imp = False
                done = True
                continue
            out.append(l)
        return "".join(out)

    # single import or no import: add block after package
    out = []
    for i, l in enumerate(lines):
        out.append(l)
        if i == pkg_i:
            out.append("\n")
            out.append("import (\n")
            out.extend(inject)
            out.append(")\n")
    return "".join(out)


def transform(src: str, pkg: str) -> str:
    src = re.sub(r"(?m)^package mcp\s*$", f"package {pkg}", src)
    src = src.replace("func (s *Service)", "func (c *Client)")
    # method bodies that call s.xxx for other methods on same type → c.xxx
    src = re.sub(r"\bs\.([a-zA-Z_][a-zA-Z0-9_]*)", r"c.\1", src)
    need_storekit = False
    need_policy = False
    for pat, rep in REPLACERS:
        if re.search(pat, src):
            if "storekit" in rep:
                need_storekit = True
            if "policy." in rep:
                need_policy = True
            src = re.sub(pat, rep, src)
    src = ensure_imports(src, need_storekit, need_policy)
    return src


CLIENT_STUB = """package {pkg}

// Client 域客户端（无全局 Service 状态；配置落盘走 storekit）。
type Client struct{{}}

// Default 供 mcp 门面委托。
var Default = &Client{{}}
"""


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("pkg")
    ap.add_argument("glob")
    ap.add_argument("--skip", action="append", default=[])
    ap.add_argument("--facade-types", default="")
    args = ap.parse_args()

    dest = MCP / args.pkg
    dest.mkdir(parents=True, exist_ok=True)
    (dest / "client.go").write_text(CLIENT_STUB.format(pkg=args.pkg), encoding="utf-8")

    moved = []
    for path in sorted(MCP.glob(args.glob)):
        if path.name in args.skip:
            continue
        if path.is_dir():
            continue
        text = path.read_text(encoding="utf-8")
        new = transform(text, args.pkg)
        (dest / path.name).write_text(new, encoding="utf-8")
        moved.append(path.name)
        path.unlink()
        print("moved", path.name)

    # facade
    types = [t.strip() for t in args.facade_types.split(",") if t.strip()]
    alias_lines = "\n".join(f"type {t} = {args.pkg}.{t}" for t in types)
    facade = f'''package mcp

import "TNexus/mcp/{args.pkg}"

{alias_lines}
'''
    (MCP / f"{args.pkg}_facade.go").write_text(facade, encoding="utf-8")
    print("wrote facade", f"{args.pkg}_facade.go", "types", types)
    print("done", len(moved), "files →", dest)


if __name__ == "__main__":
    main()
