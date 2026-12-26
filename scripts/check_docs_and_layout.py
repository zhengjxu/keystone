#!/usr/bin/env python3
"""
Zero-dependency mechanical guardrail for repository contracts, TREE.md bidirectional sync,
link integrity, directory hygiene, and anti-changelog / anti-bloat budgets.

Usage:
    python3 scripts/check-docs-and-layout.py [--repo <path>] [--config <path>]
    python3 scripts/check-docs-and-layout.py --hook {antigravity-stop,claude-stop} [--repo <path>]

Optional per-repo overrides live in `<repo>/.docguard.json`.
Exit codes:
    0  All hard guards passed (or hook mode handled gracefully with JSON stdout)
    1  One or more hard guards failed (CLI mode)
    2  Invalid CLI invocation or missing explicit --config file
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import urllib.parse
from pathlib import Path
from typing import Any


DEFAULT_CONFIG: dict[str, Any] = {
    "require_harness_symlinks": True,
    "harness_symlinks": ["CLAUDE.md", "GEMINI.md"],
    "allowed_root_files": [
        "AGENTS.md",
        "CLAUDE.md",
        "GEMINI.md",
        "README.md",
        ".gitignore",
        ".gitattributes",
        ".editorconfig",
        ".docguard.json",
        ".env.example",
        ".env.sample",
        ".env.template",
        "LICENSE",
        "LICENSE.md",
        "Package.swift",
        "Package.resolved",
        "package.json",
        "package-lock.json",
        "pnpm-lock.yaml",
        "pnpm-workspace.yaml",
        "yarn.lock",
        "tsconfig.json",
        "pyproject.toml",
        "requirements.txt",
        "uv.lock",
        "poetry.lock",
        "Cargo.toml",
        "Cargo.lock",
        "go.mod",
        "go.sum",
        "Gemfile",
        "Gemfile.lock",
        "composer.json",
        "composer.lock",
        "flake.nix",
        "flake.lock",
        "pom.xml",
        "build.gradle",
        "build.gradle.kts",
        "CMakeLists.txt",
        "Makefile",
        "Dockerfile",
    ],
    "allowed_root_dirs": [],
    "source_roots": ["Sources", "src", "pkg", "cmd", "app", "lib", "Tests", "tests"],
    "two_level_source_roots": ["Sources"],
    "ignored_dir_names": [
        ".git",
        ".build",
        ".swiftpm",
        "node_modules",
        "dist",
        "build",
        "target",
        ".venv",
        "venv",
        "__pycache__",
        ".pytest_cache",
        ".mypy_cache",
        ".ruff_cache",
        ".next",
        ".turbo",
        "coverage",
    ],
    "docs_max_depth": 2,
    "allowed_docs_root_files": [
        "PROGRESS.md",
        "TREE.md",
        "INTERFACE_CONTRACTS.md",
        "CORE.md",
        "ARCHITECTURE.md",
        "IDEAS.md",
    ],
    "allowed_docs_subdirs": [
        "specs",
        "adr",
        "runbook",
        "research",
        "references",
        "product-research",
        "tasks",
        "archive",
        "ui",
    ],
    "readme_warn_ratio": 0.8,
    "readme_max_lines": 0,
    "readme_max_bytes": 0,
    "readme_banned_link_prefixes": [
        "docs/research/",
        "docs/references/",
        "docs/archive/",
    ],
    "agents_warn_ratio": 0.8,
    "agents_max_lines": 150,
    "agents_max_bytes": 10240,
    "core_warn_ratio": 0.8,
    "core_max_lines": 100,
    "core_max_bytes": 6144,
    "progress_warn_ratio": 0.8,
    "progress_max_lines": 300,
    "progress_max_bytes": 16384,
    "progress_max_line_bytes": 600,
    "contracts_max_line_bytes": 600,
    "max_active_specs": 4,
    "contracts_banned_headings": ["接口变更台账", "Change Ledger", "Changelog"],
    "contracts_banned_fenced_patterns": [
        r"\bpublic\s+(protocol|enum|struct|class)\s+",
        r"(?i)\bCREATE\s+TABLE\b",
        r"\bexport\s+(interface|type|class|enum)\s+",
        r"^\s*type\s+[A-Z]\w*\s+(struct|interface)\s*\{",
        r"\bpub\s+(struct|enum|trait)\s+",
        r"^\s*@dataclass\b",
        r"^\s*class\s+[A-Z]\w*\s*\([^)]*\b(?:BaseModel|TypedDict)\b",
    ],
    "active_adr_max_bytes": 6144,
    "archive_prefixes": ["docs/product-research/", "docs/research/", "docs/references/", "docs/archive/"],
    "archive_paths": [],
    "banned_active_patterns": [],
    "forbidden_tracked_suffixes": [
        ".sqlite",
        ".sqlite3",
        ".sqlite-wal",
        ".sqlite-shm",
        ".sqlite-journal",
        ".db",
        ".sock",
        ".tmp",
        ".log",
        ".DS_Store",
    ],
    "forbidden_tracked_names": [".env", ".env.local"],
    "forbidden_env_exceptions": [".env.example", ".env.sample", ".env.template"],
    "forbidden_lock_exceptions": [
        "Cargo.lock",
        "package-lock.json",
        "yarn.lock",
        "pnpm-lock.yaml",
        "poetry.lock",
        "uv.lock",
        "Package.resolved",
        "Gemfile.lock",
        "composer.lock",
        "flake.lock",
    ],
}

STATUS_LINE_RE = re.compile(
    r"^\s*(?:(?:>|[-*])\s*)*(?:\*\*)?(?:文档状态|状态|Status)(?:\*\*)?\s*[:：]\s*(.+)$",
    re.IGNORECASE,
)
BRACKET_BADGE_RE = re.compile(r"\[([^\]]+)\](?!\()")
ADR_SUPERSEDED_RE = re.compile(
    r"\bSuperseded\b|已被.{0,30}取代|被.{0,30}取代|已废弃|历史归档|^[\s`*\[\(（]*已取代(?:\s|$|[（(：:·\|\]`])",
    re.IGNORECASE,
)
SPEC_ARCHIVED_RE = re.compile(r"历史归档|已归档|已合入|\bArchived\b|\bSuperseded\b|\bMerged\b", re.IGNORECASE)
SPEC_EXPLICIT_ARCHIVE_RE = re.compile(r"历史归档|已归档|\bArchived\b|\bSuperseded\b", re.IGNORECASE)
SPEC_ACTIVE_RE = re.compile(r"现行|\bActive\b", re.IGNORECASE)
PAREN_NOTE_RE = re.compile(r"（[^）]*）|\([^)]*\)")
INLINE_CODE_RE = re.compile(r"``.*?``|`[^`\n]+`")
LINK_RE = re.compile(r'!?\[[^\]]*\]\(\s*(?:<([^>\n]+)>|([^)\s]+))(?:\s+(?:"[^"]*"|\'[^\']*\'))?\s*\)')


def _merge_unique_list(base: list[Any], extra: list[Any]) -> list[Any]:
    seen: set[str] = set()
    merged: list[Any] = []
    for item in [*base, *extra]:
        key = json.dumps(item, sort_keys=True, ensure_ascii=False)
        if key not in seen:
            seen.add(key)
            merged.append(item)
    return merged


def detect_repo_root(explicit: str | None) -> Path:
    if explicit:
        return Path(explicit).resolve()
    cwd = Path.cwd().resolve()
    for candidate in [cwd, *cwd.parents]:
        if (candidate / ".git").exists():
            return candidate
    script_parent = Path(__file__).resolve().parent
    if script_parent.name == "scripts":
        return script_parent.parent
    return cwd


def load_config(repo_root: Path, explicit_config: str | None) -> dict[str, Any]:
    cfg: dict[str, Any] = {
        k: (list(v) if isinstance(v, list) else v) for k, v in DEFAULT_CONFIG.items()
    }
    if explicit_config:
        cfg_path = Path(explicit_config).resolve()
        if not cfg_path.is_file():
            raise FileNotFoundError(f"Explicit config file not found: {cfg_path}")
    else:
        cfg_path = repo_root / ".docguard.json"
        if not cfg_path.is_file():
            return cfg

    with cfg_path.open("r", encoding="utf-8") as fh:
        overrides = json.load(fh)
    if not isinstance(overrides, dict):
        raise ValueError(f"{cfg_path} must contain a JSON object")
    for key, value in overrides.items():
        if key.startswith("extra_") and key[6:] in cfg and isinstance(cfg[key[6:]], list) and isinstance(value, list):
            cfg[key[6:]] = _merge_unique_list(cfg[key[6:]], value)
        else:
            cfg[key] = value
    return cfg


def git_index_files(repo_root: Path) -> set[str]:
    if not (repo_root / ".git").exists():
        return set()
    proc = subprocess.run(
        ["git", "-C", str(repo_root), "ls-files", "-z"],
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0:
        return set()
    return {entry for entry in proc.stdout.split("\0") if entry}


def walk_disk_files(base: Path, repo_root: Path, ignored_dirs: set[str]) -> list[str]:
    if not base.exists():
        return []
    out: list[str] = []
    for root, dirs, files in os.walk(base):
        dirs[:] = sorted(d for d in dirs if d not in ignored_dirs and not d.startswith("."))
        root_path = Path(root)
        for name in sorted(files):
            if name.startswith(".") and name not in {".gitignore", ".gitattributes", ".editorconfig", ".docguard.json"}:
                continue
            rel = (root_path / name).relative_to(repo_root).as_posix()
            out.append(rel)
    return sorted(out)


def is_archive_doc(rel: str, text: str, cfg: dict[str, Any]) -> bool:
    for prefix in cfg["archive_prefixes"]:
        norm = prefix if prefix.endswith("/") else prefix + "/"
        if rel.startswith(norm):
            return True
    if rel in set(cfg["archive_paths"]):
        return True
    if rel == "docs/adr/README.md":
        return False

    header_lines = text.splitlines()[:15]

    if rel.startswith("docs/adr/"):
        for line in header_lines:
            m = STATUS_LINE_RE.match(line)
            if m and ADR_SUPERSEDED_RE.search(m.group(1)):
                return True
        return False

    if rel.startswith("docs/specs/"):
        for line in header_lines:
            m = STATUS_LINE_RE.match(line)
            if not m:
                continue
            status_val = m.group(1)
            stripped_parens = PAREN_NOTE_RE.sub("", status_val)
            badge = BRACKET_BADGE_RE.search(stripped_parens)
            if badge:
                badge_text = badge.group(1)
                has_arch = bool(SPEC_ARCHIVED_RE.search(badge_text))
                has_act = bool(SPEC_ACTIVE_RE.search(badge_text))
                if has_arch and not has_act:
                    return True
                if has_arch and has_act:
                    return bool(SPEC_EXPLICIT_ARCHIVE_RE.search(badge_text))
                # Leading status badge is authoritative (e.g. `[草案]` / `[增量现行]`); never fall through to trailing notes.
                return False
            cleaned = LINK_RE.sub("", stripped_parens).replace("`", "")
            arch_m = SPEC_ARCHIVED_RE.search(cleaned)
            act_m = SPEC_ACTIVE_RE.search(cleaned)
            if arch_m and (act_m is None or arch_m.start() < act_m.start()):
                return True
        return False

    return False


def check_harness_symlinks(repo_root: Path, cfg: dict[str, Any], errors: list[str]) -> None:
    if not (repo_root / "AGENTS.md").exists():
        errors.append("Missing root `AGENTS.md`. Create AGENTS.md as the unified harness entry.")
        return
    if not cfg.get("require_harness_symlinks", True):
        return
    for link_name in cfg["harness_symlinks"]:
        link_path = repo_root / link_name
        if not link_path.is_symlink():
            errors.append(
                f"`{link_name}` must be a symlink to `AGENTS.md` (run `ln -sf AGENTS.md {link_name}`)."
            )
            continue
        target = os.readlink(link_path)
        if target != "AGENTS.md":
            errors.append(
                f"`{link_name}` points to `{target}` instead of `AGENTS.md` (run `ln -sf AGENTS.md {link_name}`)."
            )


def check_layout_and_hygiene(
    repo_root: Path,
    cfg: dict[str, Any],
    tracked: set[str],
    errors: list[str],
) -> None:
    allowed_root_files = set(cfg["allowed_root_files"])
    allowed_root_dirs = set(cfg["allowed_root_dirs"])
    ignored_dirs = set(cfg["ignored_dir_names"])
    forbidden_suffixes = tuple(cfg["forbidden_tracked_suffixes"])
    forbidden_names = set(cfg["forbidden_tracked_names"])
    env_exceptions = set(cfg.get("forbidden_env_exceptions", []))
    lock_exceptions = set(cfg["forbidden_lock_exceptions"])
    docs_max_depth = int(cfg["docs_max_depth"])
    allowed_docs_root_files = set(cfg.get("allowed_docs_root_files", []))
    allowed_docs_subdirs = set(cfg.get("allowed_docs_subdirs", []))
    harness_dot_dirs = {".agents", ".claude", ".github"}

    all_paths = set(tracked)
    for entry in repo_root.iterdir():
        name = entry.name
        if name in ignored_dirs:
            continue
        if entry.is_file() or entry.is_symlink():
            if not name.startswith(".") or name in allowed_root_files:
                all_paths.add(name)
    for managed in ("docs", "scripts"):
        all_paths.update(walk_disk_files(repo_root / managed, repo_root, ignored_dirs))

    for rel in sorted(all_paths):
        parts = rel.split("/")
        top = parts[0]
        if len(parts) == 1:
            if top not in allowed_root_files:
                errors.append(
                    f"Unexpected root file `{rel}`. Move docs under `docs/`, scripts under `scripts/`, "
                    "or allowlist intentional manifests in `.docguard.json` (`extra_allowed_root_files`)."
                )
        elif (
            allowed_root_dirs
            and top not in allowed_root_dirs
            and top not in ignored_dirs
            and top not in harness_dot_dirs
        ):
            errors.append(
                f"Unexpected root directory `{top}` in `{rel}`. Update `docs/TREE.md` and `.docguard.json` if intentional."
            )

        if top == "docs" and any(ch.isspace() for ch in rel):
            errors.append(
                f"Whitespace in `docs/` path `{rel}`. Rename using `-` or `_` so `docs/TREE.md` and relative links stay unambiguous."
            )
        if top == "docs" and len(parts) > docs_max_depth + 1:
            errors.append(
                f"`docs/` max depth is {docs_max_depth} (`docs/<subdir>/<file>`): `{rel}` exceeds depth limit."
            )
        if top == "docs" and len(parts) == 2 and allowed_docs_root_files and parts[1] not in allowed_docs_root_files:
            allowed_list = ", ".join(sorted(allowed_docs_root_files))
            errors.append(
                f"Unexpected file directly under `docs/`: `{rel}`. Only [{allowed_list}] may live in `docs/` root; "
                "move other docs into a sanctioned `docs/<subdir>/` (e.g. `docs/research/`, `docs/specs/`, or `docs/tasks/`) "
                "and register in `docs/TREE.md`."
            )
        if top == "docs" and len(parts) >= 3 and allowed_docs_subdirs and parts[1] not in allowed_docs_subdirs:
            allowed_list = ", ".join(sorted(allowed_docs_subdirs))
            errors.append(
                f"Unexpected `docs/` subdirectory `{parts[1]}` in `{rel}`. "
                f"Use one of [{allowed_list}] (or add intentional subdirs via `extra_allowed_docs_subdirs` in `.docguard.json`)."
            )

        if rel in tracked:
            basename = parts[-1]
            is_forbidden_env = basename in forbidden_names or (
                basename.startswith(".env.") and basename not in env_exceptions
            )
            if is_forbidden_env:
                errors.append(
                    f"Forbidden secret/local file tracked in git: `{rel}`. Remove with `git rm --cached {rel}` and gitignore it."
                )
            elif any(rel.endswith(suffix) for suffix in forbidden_suffixes):
                errors.append(
                    f"Forbidden scratch/runtime artifact tracked in git: `{rel}`. Remove with `git rm --cached {rel}` and gitignore it."
                )
            elif basename.endswith(".lock") and basename not in lock_exceptions:
                errors.append(
                    f"Forbidden runtime lock file tracked in git: `{rel}`. Remove with `git rm --cached {rel}` "
                    "(or add legitimate package lockfiles to `forbidden_lock_exceptions` in `.docguard.json`)."
                )


def check_tree_bidirectional_sync(
    repo_root: Path,
    cfg: dict[str, Any],
    errors: list[str],
) -> None:
    tree_path = repo_root / "docs/TREE.md"
    if not tree_path.is_file():
        errors.append("Missing `docs/TREE.md`. Create it as the authoritative versioned repo index.")
        return

    text = tree_path.read_text(encoding="utf-8")
    ignored_dirs = set(cfg["ignored_dir_names"])

    top_dirs = {
        entry.name
        for entry in repo_root.iterdir()
        if entry.is_dir() and entry.name not in ignored_dirs and not entry.name.startswith(".")
    }
    top_dirs.update({"docs", "scripts", "Resources", ".agents", ".claude", *cfg["source_roots"]})
    top_files = set(cfg["allowed_root_files"])

    indexed_paths: set[str] = set()
    in_fence = False
    backtick_re = re.compile(r"`([^`\n]+)`")
    path_token_re = re.compile(r"[\w./+@~()-]+")
    placeholder_tokens = ("<", ">", "*", "…", "...", "X.Y", "NNNN")

    for line in text.splitlines():
        stripped = line.strip()
        if stripped.startswith("```") or stripped.startswith("~~~"):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        for match in backtick_re.finditer(line):
            token = match.group(1).strip()
            if not token or any(p in token for p in placeholder_tokens) or any(ch.isspace() for ch in token):
                continue
            if token in top_files:
                indexed_paths.add(token)
                continue
            if "/" in token and "//" not in token:
                first = token.split("/", 1)[0]
                if first in top_dirs and path_token_re.fullmatch(token):
                    indexed_paths.add(token)

    # 1. Forward check: every indexed path in docs/TREE.md must exist on disk.
    for path_str in sorted(indexed_paths):
        trimmed = path_str.rstrip("/")
        if not (repo_root / trimmed).exists():
            errors.append(
                f"Stale entry in `docs/TREE.md`: `{path_str}` does not exist on disk. Remove or update it."
            )

    # 2. Reverse check: every real doc under docs/, every file in scripts/ & Resources/, and existing key root files.
    actual_root_names = {entry.name for entry in repo_root.iterdir()}
    actual_top_dirs = {
        entry.name
        for entry in repo_root.iterdir()
        if entry.is_dir() and entry.name not in ignored_dirs and not entry.name.startswith(".")
    }

    required_files: set[str] = set()
    for root_file in ("README.md", "AGENTS.md", "CLAUDE.md", "GEMINI.md", ".gitignore", ".docguard.json"):
        if root_file in actual_root_names:
            required_files.add(root_file)
    for rel in walk_disk_files(repo_root / "docs", repo_root, ignored_dirs):
        if rel.endswith(".md"):
            required_files.add(rel)
    for managed_dir in ("scripts", "Resources"):
        if managed_dir in actual_top_dirs:
            for rel in walk_disk_files(repo_root / managed_dir, repo_root, ignored_dirs):
                required_files.add(rel)

    for expected in sorted(required_files):
        if expected not in indexed_paths:
            errors.append(
                f"Missing from `docs/TREE.md` index: `{expected}`. Register it in `docs/TREE.md` with its role/status."
            )

    # 3. Reverse check: top-level source/test roots (case-exact on macOS APFS) and immediate subsystem dirs.
    required_dirs: set[str] = set()
    two_level_roots = set(cfg.get("two_level_source_roots", ["Sources"]))
    if (repo_root / "docs/ui").is_dir():
        required_dirs.add("docs/ui/")
    for src_root in cfg["source_roots"]:
        if src_root not in actual_top_dirs:
            continue
        root_dir = repo_root / src_root
        required_dirs.add(f"{src_root}/")
        for child in sorted(root_dir.iterdir()):
            if child.is_dir() and child.name not in ignored_dirs and not child.name.startswith("."):
                required_dirs.add(f"{src_root}/{child.name}/")
                if src_root in two_level_roots:
                    for sub in sorted(child.iterdir()):
                        if sub.is_dir() and sub.name not in ignored_dirs and not sub.name.startswith("."):
                            required_dirs.add(f"{src_root}/{child.name}/{sub.name}/")

    for req_dir in sorted(required_dirs):
        without_slash = req_dir.rstrip("/")
        if req_dir not in indexed_paths and without_slash not in indexed_paths:
            errors.append(
                f"Missing directory in `docs/TREE.md` index: `{req_dir}`. Update `docs/TREE.md` when adding subsystems."
            )


def _format_budget_parts(line_count: int, max_lines: int, byte_count: int, max_bytes: int) -> str:
    parts: list[str] = []
    if max_lines > 0:
        parts.append(f"{line_count}/{max_lines} lines")
    if max_bytes > 0:
        parts.append(f"{byte_count}/{max_bytes} B")
    return ", ".join(parts)


def check_markdown_links_budgets_and_antilog(
    repo_root: Path,
    cfg: dict[str, Any],
    errors: list[str],
    warnings: list[str],
) -> None:
    ignored_dirs = set(cfg["ignored_dir_names"])
    md_paths: list[Path] = []
    for root_doc in ("README.md", "AGENTS.md"):
        p = repo_root / root_doc
        if p.is_file():
            md_paths.append(p)
    for rel in walk_disk_files(repo_root / "docs", repo_root, ignored_dirs):
        if rel.endswith(".md"):
            md_paths.append(repo_root / rel)
    md_paths.sort()

    fenced_code_res = [re.compile(pat) for pat in cfg["contracts_banned_fenced_patterns"]]
    banned_active_specs = cfg.get("banned_active_patterns", [])
    normalized_banned_headings = [
        (h, h.lstrip("#").strip().lower()) for h in cfg["contracts_banned_headings"]
    ]
    active_specs: list[str] = []

    for md_path in md_paths:
        rel = md_path.relative_to(repo_root).as_posix()
        raw = md_path.read_bytes()
        try:
            text = raw.decode("utf-8")
        except UnicodeDecodeError:
            errors.append(f"Non-UTF-8 markdown file: `{rel}`.")
            continue

        lines = text.splitlines()
        archive = is_archive_doc(rel, text, cfg)
        if rel.startswith("docs/specs/") and not archive:
            active_specs.append(rel)

        # 1. Zero broken relative markdown links (across ALL docs, including archives).
        in_fence = False
        for idx, line in enumerate(lines, start=1):
            trimmed = line.strip()
            if trimmed.startswith("```") or trimmed.startswith("~~~"):
                in_fence = not in_fence
                continue
            if in_fence:
                continue
            clean_line = INLINE_CODE_RE.sub("", line)
            for match in LINK_RE.finditer(clean_line):
                target = match.group(1) or match.group(2)
                if target.startswith(("http://", "https://", "mailto:", "file://", "data:", "#")):
                    continue
                path_part = target.split("#", 1)[0].split("?", 1)[0]
                if not path_part:
                    continue
                decoded = urllib.parse.unquote(path_part)
                resolved = (md_path.parent / decoded).resolve()
                if not resolved.exists():
                    errors.append(
                        f"Broken relative markdown link in `{rel}:{idx}` -> `{target}` (resolved: `{resolved}`)."
                    )

        # 2. Optional repo-specific stale claim bans on non-archive docs.
        if not archive:
            for item in banned_active_specs:
                pattern = item["pattern"] if isinstance(item, dict) else str(item)
                reason = (
                    item.get("reason", "Banned stale claim found.")
                    if isinstance(item, dict)
                    else "Banned stale claim found."
                )
                if re.search(pattern, text):
                    errors.append(f"`{rel}` matches banned active pattern `{pattern}`: {reason}")

        # 3. File-specific budgets & structural anti-changelog guards.
        if rel == "README.md":
            readme_max_lines = int(cfg.get("readme_max_lines", 0))
            readme_max_bytes = int(cfg.get("readme_max_bytes", 0))
            readme_warn_ratio = float(cfg.get("readme_warn_ratio", 0.8))
            banned_prefixes = [
                p if p.endswith("/") else p + "/" for p in cfg.get("readme_banned_link_prefixes", [])
            ]
            over_readme_hard = False
            if readme_max_lines > 0 and len(lines) > readme_max_lines:
                errors.append(
                    f"`README.md` has {len(lines)} lines (max {readme_max_lines}). "
                    "Keep `README.md` as a concise overview/navigation entry; register individual files in `docs/TREE.md`."
                )
                over_readme_hard = True
            if readme_max_bytes > 0 and len(raw) > readme_max_bytes:
                errors.append(
                    f"`README.md` is {len(raw)} bytes (max {readme_max_bytes}). "
                    "Do not turn `README.md` into a shadow file catalog; use `docs/TREE.md` as the single file index."
                )
                over_readme_hard = True
            if not over_readme_hard and 0.0 < readme_warn_ratio < 1.0:
                warn_hit_lines = readme_max_lines > 0 and len(lines) >= int(readme_max_lines * readme_warn_ratio)
                warn_hit_bytes = readme_max_bytes > 0 and len(raw) >= int(readme_max_bytes * readme_warn_ratio)
                if warn_hit_lines or warn_hit_bytes:
                    ratios = []
                    if readme_max_lines > 0:
                        ratios.append(len(lines) / readme_max_lines)
                    if readme_max_bytes > 0:
                        ratios.append(len(raw) / readme_max_bytes)
                    pct = max(ratios) * 100.0
                    budget_str = _format_budget_parts(len(lines), readme_max_lines, len(raw), readme_max_bytes)
                    warnings.append(
                        f"`README.md` is at {pct:.0f}% of budget ({budget_str}). "
                        "Keep per-file catalogs in `docs/TREE.md` rather than duplicating them in `README.md`."
                    )
            if banned_prefixes:
                in_fence_rm = False
                for idx, line in enumerate(lines, start=1):
                    trimmed = line.strip()
                    if trimmed.startswith("```") or trimmed.startswith("~~~"):
                        in_fence_rm = not in_fence_rm
                        continue
                    if in_fence_rm:
                        continue
                    clean_line = INLINE_CODE_RE.sub("", line)
                    for match in LINK_RE.finditer(clean_line):
                        raw_target = (match.group(1) or match.group(2)).split("#", 1)[0].split("?", 1)[0]
                        target = urllib.parse.unquote(raw_target).lstrip("./")
                        for prefix in banned_prefixes:
                            if target.startswith(prefix):
                                errors.append(
                                    f"`README.md:{idx}` links directly to `{target}` under banned catalog prefix `{prefix}`. "
                                    "Register individual docs in `docs/TREE.md` and link `README.md` to `docs/TREE.md` instead."
                                )
                                break

        if rel == "AGENTS.md":
            max_lines = int(cfg["agents_max_lines"])
            max_bytes = int(cfg["agents_max_bytes"])
            warn_ratio = float(cfg.get("agents_warn_ratio", 0.8))
            over_hard = False
            if max_lines > 0 and len(lines) > max_lines:
                errors.append(
                    f"`AGENTS.md` has {len(lines)} lines (max {max_lines}). Move enforceable rules to tests/scripts."
                )
                over_hard = True
            if max_bytes > 0 and len(raw) > max_bytes:
                errors.append(
                    f"`AGENTS.md` is {len(raw)} bytes (max {max_bytes}). Keep only contract pointers & irreducible judgment."
                )
                over_hard = True
            if not over_hard and 0.0 < warn_ratio < 1.0:
                hit_lines = max_lines > 0 and len(lines) >= int(max_lines * warn_ratio)
                hit_bytes = max_bytes > 0 and len(raw) >= int(max_bytes * warn_ratio)
                if hit_lines or hit_bytes:
                    ratios = []
                    if max_lines > 0:
                        ratios.append(len(lines) / max_lines)
                    if max_bytes > 0:
                        ratios.append(len(raw) / max_bytes)
                    pct = max(ratios) * 100.0
                    budget_str = _format_budget_parts(len(lines), max_lines, len(raw), max_bytes)
                    warnings.append(
                        f"`AGENTS.md` is at {pct:.0f}% of budget ({budget_str}). "
                        "Check if any older prose rules can be moved into mechanical tests."
                    )

        elif rel == "docs/CORE.md":
            max_lines = int(cfg.get("core_max_lines", 100))
            max_bytes = int(cfg.get("core_max_bytes", 6144))
            warn_ratio = float(cfg.get("core_warn_ratio", 0.8))
            over_hard = False
            if max_lines > 0 and len(lines) > max_lines:
                errors.append(
                    f"`docs/CORE.md` has {len(lines)} lines (max {max_lines}). "
                    "Keep `docs/CORE.md` focused on mission, core principles, values, and explicit non-goals."
                )
                over_hard = True
            if max_bytes > 0 and len(raw) > max_bytes:
                errors.append(
                    f"`docs/CORE.md` is {len(raw)} bytes (max {max_bytes}). "
                    "Move architecture diagrams to `docs/ARCHITECTURE.md` and detailed requirements to `docs/specs/`."
                )
                over_hard = True
            if not over_hard and 0.0 < warn_ratio < 1.0:
                hit_lines = max_lines > 0 and len(lines) >= int(max_lines * warn_ratio)
                hit_bytes = max_bytes > 0 and len(raw) >= int(max_bytes * warn_ratio)
                if hit_lines or hit_bytes:
                    ratios = []
                    if max_lines > 0:
                        ratios.append(len(lines) / max_lines)
                    if max_bytes > 0:
                        ratios.append(len(raw) / max_bytes)
                    pct = max(ratios) * 100.0
                    budget_str = _format_budget_parts(len(lines), max_lines, len(raw), max_bytes)
                    warnings.append(
                        f"`docs/CORE.md` is at {pct:.0f}% of budget ({budget_str}). "
                        "Keep the project charter concise so L0 must-read stays lightweight."
                    )

        elif rel == "docs/PROGRESS.md":
            max_lines = int(cfg["progress_max_lines"])
            max_bytes = int(cfg["progress_max_bytes"])
            max_line_bytes = int(cfg["progress_max_line_bytes"])
            warn_ratio = float(cfg["progress_warn_ratio"])

            over_size_hard = False
            if max_lines > 0 and len(lines) > max_lines:
                errors.append(
                    f"`docs/PROGRESS.md` has {len(lines)} lines (max {max_lines}). "
                    "Run Mode C-1 cold-archiving & compaction: move completed milestone logs verbatim to `docs/archive/`, "
                    "fold them into 1 row in the Milestone Summary table (with archive link & `git show <sha>`), and keep latest 8 handoffs."
                )
                over_size_hard = True
            if max_bytes > 0 and len(raw) > max_bytes:
                errors.append(
                    f"`docs/PROGRESS.md` is {len(raw)} bytes (max {max_bytes}). "
                    "Run Mode C-1 cold-archiving & compaction (`docs/archive/` + Milestone Summary fold) to keep the live board lightweight."
                )
                over_size_hard = True
            if max_line_bytes > 0:
                for idx, line in enumerate(lines, start=1):
                    line_bytes = len(line.encode("utf-8"))
                    if line_bytes > max_line_bytes:
                        errors.append(
                            f"`docs/PROGRESS.md:{idx}` is {line_bytes} bytes (max {max_line_bytes}). "
                            "Split dense bullets or move detailed logs to `docs/tasks/` (active) or `docs/archive/` (completed)."
                        )

            if not over_size_hard and 0.0 < warn_ratio < 1.0:
                hit_lines = max_lines > 0 and len(lines) >= int(max_lines * warn_ratio)
                hit_bytes = max_bytes > 0 and len(raw) >= int(max_bytes * warn_ratio)
                if hit_lines or hit_bytes:
                    ratios = []
                    if max_lines > 0:
                        ratios.append(len(lines) / max_lines)
                    if max_bytes > 0:
                        ratios.append(len(raw) / max_bytes)
                    pct = max(ratios) * 100.0
                    budget_str = _format_budget_parts(len(lines), max_lines, len(raw), max_bytes)
                    warnings.append(
                        f"`docs/PROGRESS.md` is at {pct:.0f}% of budget ({budget_str}). "
                        "Consider running Mode C-1: archive completed milestone logs to `docs/archive/` and fold them into the Milestone Summary table."
                    )

        elif rel == "docs/INTERFACE_CONTRACTS.md":
            # No total line/byte cap (scales with system complexity); block changelogs, stuffed rows, copied code blocks.
            max_line_bytes = int(cfg["contracts_max_line_bytes"])
            in_code_fence = False
            for idx, line in enumerate(lines, start=1):
                line_bytes = len(line.encode("utf-8"))
                if max_line_bytes > 0 and line_bytes > max_line_bytes:
                    errors.append(
                        f"`docs/INTERFACE_CONTRACTS.md:{idx}` is {line_bytes} bytes (max {max_line_bytes}). "
                        "Never stuff multi-paragraph change logs onto one table row; use git commits."
                    )
                trimmed = line.strip()
                if trimmed.startswith("```") or trimmed.startswith("~~~"):
                    in_code_fence = not in_code_fence
                    continue
                if in_code_fence:
                    for regex in fenced_code_res:
                        if regex.search(line):
                            errors.append(
                                f"`docs/INTERFACE_CONTRACTS.md:{idx}` copy-pastes source/DDL declaration (`{trimmed[:60]}`). "
                                "Point to the authoritative source file in §1 instead of duplicating definitions."
                            )
                            break
                elif trimmed.startswith("#"):
                    heading_text = trimmed.lstrip("#").strip().lower()
                    for raw_banned, norm_banned in normalized_banned_headings:
                        if norm_banned and norm_banned in heading_text:
                            errors.append(
                                f"`docs/INTERFACE_CONTRACTS.md:{idx}` contains retired changelog heading `{raw_banned}`. "
                                "Record change history in git commits and update current clauses in place."
                            )
                            break

        elif rel.startswith("docs/adr/") and rel != "docs/adr/README.md" and not archive:
            max_adr_bytes = int(cfg["active_adr_max_bytes"])
            if max_adr_bytes > 0 and len(raw) > max_adr_bytes:
                errors.append(
                    f"Active ADR `{rel}` is {len(raw)} bytes (max {max_adr_bytes}). "
                    "Keep active ADRs focused on Context, Decision, Rejected Alternatives, and Consequences."
                )

    max_active_specs = int(cfg.get("max_active_specs", 4))
    if max_active_specs > 0 and len(active_specs) > max_active_specs:
        warnings.append(
            f"`docs/specs/` has {len(active_specs)} active specs (soft threshold {max_active_specs}): "
            f"{', '.join(active_specs)}. Consider running Mode C-2 (Spec Compaction): merge completed delta specs "
            "into the baseline spec and move merged originals to `docs/archive/`."
        )


def run_all_checks(repo_root: Path, cfg: dict[str, Any]) -> tuple[list[str], list[str]]:
    tracked = git_index_files(repo_root)
    errors: list[str] = []
    warnings: list[str] = []

    check_harness_symlinks(repo_root, cfg, errors)
    check_layout_and_hygiene(repo_root, cfg, tracked, errors)
    check_tree_bidirectional_sync(repo_root, cfg, errors)
    check_markdown_links_budgets_and_antilog(repo_root, cfg, errors, warnings)
    return errors, warnings


def _read_hook_stdin() -> dict[str, Any]:
    if sys.stdin.isatty():
        return {}
    raw = sys.stdin.read().strip()
    if not raw:
        return {}
    try:
        parsed = json.loads(raw)
        return parsed if isinstance(parsed, dict) else {}
    except json.JSONDecodeError:
        return {}


def run_hook_mode(hook_kind: str, explicit_repo: str | None, explicit_config: str | None) -> int:
    payload = _read_hook_stdin()
    if os.environ.get("SKIP_DOC_GUARDS") == "1":
        print("{}")
        return 0

    if hook_kind == "antigravity-stop":
        if payload.get("continuationActive"):
            print("{}")
            return 0
        reason = payload.get("terminationReason")
        if reason and reason != "NO_TOOL_CALL":
            print("{}")
            return 0
    elif hook_kind == "claude-stop":
        if payload.get("stop_hook_active"):
            print("{}")
            return 0

    repo_hint = explicit_repo
    if not repo_hint:
        cwd_hint = payload.get("cwd")
        if isinstance(cwd_hint, str) and cwd_hint:
            repo_hint = cwd_hint
        else:
            ws = payload.get("workspacePaths")
            if isinstance(ws, list) and ws and isinstance(ws[0], str):
                repo_hint = ws[0]

    repo_root = detect_repo_root(repo_hint)
    try:
        cfg = load_config(repo_root, explicit_config)
    except (FileNotFoundError, ValueError, json.JSONDecodeError) as exc:
        msg = f"Repo contracts guard config error: {exc}"
        decision = "continue" if hook_kind == "antigravity-stop" else "block"
        print(json.dumps({"decision": decision, "reason": msg}, ensure_ascii=False))
        return 0

    errors, _warnings = run_all_checks(repo_root, cfg)
    if not errors:
        print("{}")
        return 0

    max_shown = 10
    listed = "\n".join(f"{i}. {err}" for i, err in enumerate(errors[:max_shown], start=1))
    extra = f"\n... and {len(errors) - max_shown} more violation(s)." if len(errors) > max_shown else ""
    reason_text = (
        f"Repo contracts guard failed with {len(errors)} violation(s). "
        "All task types (code, docs, research, config) must follow repo layout & TREE.md single-index contracts. "
        f"Fix these violations and re-run `python3 scripts/check-docs-and-layout.py` before finishing:\n{listed}{extra}"
    )
    decision = "continue" if hook_kind == "antigravity-stop" else "block"
    print(json.dumps({"decision": decision, "reason": reason_text}, ensure_ascii=False))
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="Check repo contracts, TREE.md sync, links, and anti-bloat budgets.")
    parser.add_argument("--repo", default=None, help="Repository root path (default: auto-detect)")
    parser.add_argument("--config", default=None, help="Path to optional .docguard.json override")
    parser.add_argument(
        "--hook",
        choices=["antigravity-stop", "claude-stop"],
        default=None,
        help="Run as an Agent Stop hook (reads JSON on stdin and emits strict JSON decision on stdout)",
    )
    args = parser.parse_args()

    if args.hook:
        return run_hook_mode(args.hook, args.repo, args.config)

    repo_root = detect_repo_root(args.repo)
    try:
        cfg = load_config(repo_root, args.config)
    except (FileNotFoundError, ValueError, json.JSONDecodeError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2

    errors, warnings = run_all_checks(repo_root, cfg)

    for w in warnings:
        print(f"WARN: {w}", file=sys.stderr)

    if errors:
        print(f"FAIL: {len(errors)} guardrail violation(s) in {repo_root}:", file=sys.stderr)
        for i, err in enumerate(errors, start=1):
            print(f"  {i}. {err}", file=sys.stderr)
        return 1

    print(f"PASS: repo contracts & layout guards clean ({repo_root}).")
    return 0


if __name__ == "__main__":
    sys.exit(main())
