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
    "tree_indexed_dirs": ["scripts"],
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
    "agents_max_bytes": 12288,
    "core_warn_ratio": 0.8,
    "core_max_lines": 100,
    "core_max_bytes": 6144,
    "progress_warn_ratio": 0.8,
    "progress_max_lines": 300,
    "progress_max_bytes": 16384,
    "progress_max_line_bytes": 600,
    "progress_max_handoff_rows": 8,
    "progress_banned_placeholders": ["见提交", "TBD", "TODO(sha)", "<sha>", "待提交", "待补提交", "待填提交"],
    "progress_verify_handoff_shas": True,
    "contracts_max_line_bytes": 600,
    "max_active_specs": 4,
    "check_adr_index_sync": True,
    "check_archive_placement": True,
    "check_migratable_relative_links": True,
    "check_tree_status_sync": True,
    "ideas_allowed_statuses": ["inbox", "assessing", "go", "parked", "killed"],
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
SPEC_MERGED_RE = re.compile(r"已合入|\bMerged\b", re.IGNORECASE)
SPEC_DELTA_RE = re.compile(r"增量|\bDelta\b", re.IGNORECASE)
SPEC_ACTIVE_RE = re.compile(r"现行|活跃|\bActive\b", re.IGNORECASE)
PAREN_NOTE_RE = re.compile(r"（[^）]*）|\([^)]*\)")
INLINE_CODE_RE = re.compile(r"``.*?``|`[^`\n]+`")
URI_SCHEME_RE = re.compile(r"^[a-zA-Z][a-zA-Z0-9+.-]*:")
FENCE_OPEN_RE = re.compile(r"^ {0,3}(`{3,}|~{3,})(.*)$")
LINK_RE = re.compile(
    r'!?\[(?:[^\[\]]|\[[^\[\]]*\])*\]\(\s*(?:<([^>\n]+)>|((?:[^()\s]|\([^()\s]*\))+))(?:\s+(?:"[^"]*"|\'[^\']*\'))?\s*\)'
)
LINK_LABEL_RE = re.compile(
    r'!?\[((?:[^\[\]]|\[[^\[\]]*\])*)\]\(\s*(?:<[^>\n]+>|(?:[^()\s]|\([^()\s]*\))+)(?:\s+(?:"[^"]*"|\'[^\']*\'))?\s*\)'
)
HEX_SHA_RE = re.compile(r"(?<![0-9a-zA-Z_#])[0-9a-f]{7,40}(?![0-9a-zA-Z_])")
CALENDAR_DATE_8_RE = re.compile(r"^(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])$")
GIT_SHOW_SHA_RE = re.compile(r"\bgit\s+show\s+([0-9a-f]{7,40}):", re.IGNORECASE)
GIT_SHOW_EXAMPLE_CODE_RE = re.compile(r"`git\s+show\s+<sha>(?::[^`\n]+)?`", re.IGNORECASE)
IDEA_ID_RE = re.compile(r"^IDEA-\d+$", re.IGNORECASE)
TABLE_SEP_CELL_RE = re.compile(r"^:?-{1,}:?$")


def _is_external_or_anchor(target: str) -> bool:
    return target.startswith("#") or bool(URI_SCHEME_RE.match(target))


def _iter_link_targets(clean_line: str) -> list[str]:
    targets: list[str] = []
    for match in LINK_RE.finditer(clean_line):
        targets.append(match.group(1) or match.group(2))
        full = match.group(0)
        if "[" in full[2 if full.startswith("![") else 1 :]:
            label_m = LINK_LABEL_RE.fullmatch(full)
            if label_m:
                for inner in LINK_RE.finditer(label_m.group(1)):
                    targets.append(inner.group(1) or inner.group(2))
    return targets


def _match_fence_open(line: str) -> tuple[str, int] | None:
    m = FENCE_OPEN_RE.match(line)
    if not m:
        return None
    marker, info = m.group(1), m.group(2)
    # CommonMark: backtick fence info strings cannot contain backticks.
    if marker[0] == "`" and "`" in info:
        return None
    return (marker[0], len(marker))


def _is_fence_close(line: str, fence_char: str, fence_len: int) -> bool:
    m = FENCE_OPEN_RE.match(line)
    if not m:
        return False
    marker, trailing = m.group(1), m.group(2)
    return marker[0] == fence_char and len(marker) >= fence_len and not trailing.strip()


def _merge_unique_list(base: list[Any], extra: list[Any]) -> list[Any]:
    seen: set[str] = set()
    merged: list[Any] = []
    for item in [*base, *extra]:
        key = json.dumps(item, sort_keys=True, ensure_ascii=False)
        if key not in seen:
            seen.add(key)
            merged.append(item)
    return merged


def detect_repo_root(explicit: str | None, *, walk_up_git: bool = False) -> Path:
    if explicit:
        start = Path(explicit).resolve()
        if not walk_up_git:
            return start
        for candidate in [start, *start.parents]:
            if (candidate / ".git").exists():
                return candidate
        return start
    cwd = Path.cwd().resolve()
    for candidate in [cwd, *cwd.parents]:
        if (candidate / ".git").exists():
            return candidate
    script_parent = Path(__file__).resolve().parent
    if script_parent.name == "scripts":
        return script_parent.parent
    return cwd


def _validate_config_value(cfg_path: Path, key: str, value: Any, default_val: Any) -> None:
    if isinstance(default_val, bool):
        if not isinstance(value, bool):
            raise ValueError(f"{cfg_path}: `{key}` must be a boolean")
    elif isinstance(default_val, int):
        if not isinstance(value, int) or isinstance(value, bool):
            raise ValueError(f"{cfg_path}: `{key}` must be an integer")
    elif isinstance(default_val, float):
        if not isinstance(value, (int, float)) or isinstance(value, bool):
            raise ValueError(f"{cfg_path}: `{key}` must be a number")
    elif isinstance(default_val, list):
        if not isinstance(value, list):
            raise ValueError(f"{cfg_path}: `{key}` must be a JSON array")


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
        if key.startswith(("$", "_")):
            continue
        if key.startswith("extra_") and key[6:] in DEFAULT_CONFIG and isinstance(DEFAULT_CONFIG[key[6:]], list):
            if not isinstance(value, list):
                raise ValueError(f"{cfg_path}: `{key}` must be a JSON array")
            cfg[key[6:]] = _merge_unique_list(cfg[key[6:]], value)
        elif key in DEFAULT_CONFIG:
            _validate_config_value(cfg_path, key, value, DEFAULT_CONFIG[key])
            cfg[key] = list(value) if isinstance(value, list) else value
        else:
            raise ValueError(
                f"{cfg_path}: unknown config key `{key}`. Check DEFAULT_CONFIG in `scripts/check-docs-and-layout.py`."
            )
    return cfg


def git_index_files(repo_root: Path) -> set[str]:
    if not (repo_root / ".git").exists():
        return set()
    try:
        proc = subprocess.run(
            ["git", "-C", str(repo_root), "ls-files", "-z"],
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="surrogateescape",
            check=False,
        )
    except OSError:
        return set()
    if proc.returncode != 0:
        return set()
    return {entry for entry in proc.stdout.split("\0") if entry}


def _git_ignored_dirs(repo_root: Path, dir_names: list[str]) -> set[str]:
    if not dir_names or not (repo_root / ".git").exists():
        return set()
    payload = "\0".join(f"{name}/" for name in dir_names) + "\0"
    try:
        proc = subprocess.run(
            ["git", "-C", str(repo_root), "check-ignore", "-z", "--stdin"],
            input=payload,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="surrogateescape",
            check=False,
        )
    except OSError:
        return set()
    if proc.returncode not in (0, 1):
        return set()
    return {entry.rstrip("/") for entry in proc.stdout.split("\0") if entry}


def _is_adr_superseded_text(raw: str) -> bool:
    cleaned = PAREN_NOTE_RE.sub("", LINK_RE.sub("", raw)).replace("`", "").strip()
    return bool(ADR_SUPERSEDED_RE.search(cleaned))


def _is_spec_archived_status(raw: str) -> bool:
    no_links = LINK_RE.sub("", raw)
    stripped_parens = PAREN_NOTE_RE.sub("", no_links)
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
    cleaned = stripped_parens.replace("`", "")
    arch_m = SPEC_ARCHIVED_RE.search(cleaned)
    act_m = SPEC_ACTIVE_RE.search(cleaned)
    return bool(arch_m and (act_m is None or arch_m.start() < act_m.start()))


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
    if rel in {"docs/adr/README.md", "docs/specs/README.md"}:
        return False

    header_lines = text.splitlines()[:15]

    if rel.startswith("docs/adr/"):
        for line in header_lines:
            m = STATUS_LINE_RE.match(line)
            if m and _is_adr_superseded_text(m.group(1)):
                return True
        return False

    if rel.startswith("docs/specs/"):
        for line in header_lines:
            m = STATUS_LINE_RE.match(line)
            if not m:
                continue
            if _is_spec_archived_status(m.group(1)):
                return True
            return False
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
    reported_bad_root_dirs: set[str] = set()
    unlisted_root_dirs: list[str] = []
    for entry in sorted(repo_root.iterdir()):
        name = entry.name
        if name in ignored_dirs:
            continue
        if entry.is_file() or entry.is_symlink():
            if not name.startswith(".") or name in allowed_root_files:
                all_paths.add(name)
        elif (
            entry.is_dir()
            and allowed_root_dirs
            and not name.startswith(".")
            and name not in harness_dot_dirs
            and name not in allowed_root_dirs
        ):
            unlisted_root_dirs.append(name)
    if unlisted_root_dirs:
        git_ignored = _git_ignored_dirs(repo_root, unlisted_root_dirs)
        for name in unlisted_root_dirs:
            if name in git_ignored:
                continue
            reported_bad_root_dirs.add(name)
            errors.append(
                f"Unexpected root directory `{name}/`. Update `docs/TREE.md` and `.docguard.json` (`allowed_root_dirs`) if intentional."
            )
    for managed in ("docs", *cfg.get("tree_indexed_dirs", ["scripts"])):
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
            and top not in reported_bad_root_dirs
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
                    "(or add legitimate package lockfiles to `extra_forbidden_lock_exceptions` in `.docguard.json`)."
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

    tree_indexed_dirs = list(cfg.get("tree_indexed_dirs", ["scripts"]))
    top_dirs = {
        entry.name
        for entry in repo_root.iterdir()
        if entry.is_dir() and entry.name not in ignored_dirs and not entry.name.startswith(".")
    }
    top_dirs.update({"docs", ".agents", ".claude", *tree_indexed_dirs, *cfg["source_roots"]})
    top_files = set(cfg["allowed_root_files"])

    indexed_paths: set[str] = set()
    backtick_re = re.compile(r"`([^`\n]+)`")
    path_token_re = re.compile(r"[\w./+@~()（）·-]+")
    placeholder_tokens = ("<", ">", "*", "…", "...", "X.Y", "NNNN")

    for _, clean_line, excluded in _strip_html_comments_from_lines(text.splitlines()):
        if excluded:
            continue
        for match in backtick_re.finditer(clean_line):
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

    # 2. Reverse check: every real doc under docs/, every file in tree_indexed_dirs, and existing key root files.
    actual_root_names = {entry.name for entry in repo_root.iterdir()}
    actual_top_dirs = {
        entry.name
        for entry in repo_root.iterdir()
        if entry.is_dir() and entry.name not in ignored_dirs and not entry.name.startswith(".")
    }

    required_files: set[str] = set()
    for root_file in ("README.md", "AGENTS.md", *cfg.get("harness_symlinks", []), ".gitignore", ".docguard.json"):
        if root_file in actual_root_names:
            required_files.add(root_file)
    for rel in walk_disk_files(repo_root / "docs", repo_root, ignored_dirs):
        if rel.endswith(".md"):
            required_files.add(rel)
    for managed_dir in tree_indexed_dirs:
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
        if rel.startswith("docs/specs/") and rel != "docs/specs/README.md" and not archive:
            active_specs.append(rel)

        # 1. Zero broken relative markdown links (across ALL docs, including archives).
        cleaned_lines = _strip_html_comments_from_lines(lines)
        for idx, line, excluded in cleaned_lines:
            if excluded:
                continue
            clean_line = INLINE_CODE_RE.sub("", line)
            for target in _iter_link_targets(clean_line):
                if _is_external_or_anchor(target):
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
                if isinstance(item, dict):
                    raw_pattern = item.get("pattern")
                    if not isinstance(raw_pattern, str) or not raw_pattern:
                        raise ValueError(
                            "`.docguard.json`: each object in `banned_active_patterns` must have a non-empty string `pattern`."
                        )
                    pattern = raw_pattern
                    reason = str(item.get("reason", "Banned stale claim found."))
                elif isinstance(item, str):
                    pattern = item
                    reason = "Banned stale claim found."
                else:
                    raise ValueError(
                        "`.docguard.json`: entries in `banned_active_patterns` must be strings or `{pattern, reason}` objects."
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
                repo_root_resolved = repo_root.resolve()
                for idx, line, excluded in cleaned_lines:
                    if excluded:
                        continue
                    clean_line = INLINE_CODE_RE.sub("", line)
                    for match in LINK_RE.finditer(clean_line):
                        raw_full = match.group(1) or match.group(2)
                        if _is_external_or_anchor(raw_full):
                            continue
                        raw_target = raw_full.split("#", 1)[0].split("?", 1)[0]
                        if not raw_target:
                            continue
                        decoded = urllib.parse.unquote(raw_target)
                        resolved = (md_path.parent / decoded).resolve()
                        try:
                            norm_rel = resolved.relative_to(repo_root_resolved).as_posix()
                        except ValueError:
                            continue
                        for prefix in banned_prefixes:
                            if norm_rel.startswith(prefix):
                                errors.append(
                                    f"`README.md:{idx}` links directly to `{norm_rel}` under banned catalog prefix `{prefix}`. "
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
                    "Move active details to `docs/tasks/` or run Mode C-1 cold-archiving & compaction: move completed milestone logs verbatim to `docs/archive/`, "
                    "fold them into 1 row in the Milestone Summary table (with archive link & `git show <sha>`), and keep latest 8 handoffs."
                )
                over_size_hard = True
            if max_bytes > 0 and len(raw) > max_bytes:
                errors.append(
                    f"`docs/PROGRESS.md` is {len(raw)} bytes (max {max_bytes}). "
                    "Move active details to `docs/tasks/` or run Mode C-1 cold-archiving & compaction (`docs/archive/` + Milestone Summary fold) to keep the live board lightweight."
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
                        "Keep active details in `docs/tasks/` and consider running Mode C-1 to archive completed milestone logs to `docs/archive/`."
                    )

        elif rel == "docs/INTERFACE_CONTRACTS.md":
            # No total line/byte cap (scales with system complexity); block changelogs, stuffed rows, copied code blocks.
            max_line_bytes = int(cfg["contracts_max_line_bytes"])
            fence_state: tuple[str, int] | None = None
            for idx, line in enumerate(lines, start=1):
                line_bytes = len(line.encode("utf-8"))
                if max_line_bytes > 0 and line_bytes > max_line_bytes:
                    errors.append(
                        f"`docs/INTERFACE_CONTRACTS.md:{idx}` is {line_bytes} bytes (max {max_line_bytes}). "
                        "Never stuff multi-paragraph change logs onto one table row; use git commits."
                    )
                trimmed = line.strip()
                if fence_state is None:
                    opened = _match_fence_open(line)
                    if opened is not None:
                        fence_state = opened
                        continue
                else:
                    if _is_fence_close(line, fence_state[0], fence_state[1]):
                        fence_state = None
                        continue
                if fence_state is not None:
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


def _strip_html_comments_from_lines(lines: list[str]) -> list[tuple[int, str, bool]]:
    """Returns (1-based line_no, text_without_html_comments, inside_code_fence)."""
    out: list[tuple[int, str, bool]] = []
    fence_state: tuple[str, int] | None = None
    in_comment = False
    for idx, line in enumerate(lines, start=1):
        if not in_comment:
            if fence_state is None:
                opened = _match_fence_open(line)
                if opened is not None:
                    fence_state = opened
                    out.append((idx, "", True))
                    continue
            else:
                if _is_fence_close(line, fence_state[0], fence_state[1]):
                    fence_state = None
                out.append((idx, "", True))
                continue

        cur = line
        pieces: list[str] = []
        i = 0
        n = len(cur)
        code_fence_len = 0
        while i < n:
            if in_comment:
                end_pos = cur.find("-->", i)
                if end_pos == -1:
                    i = n
                else:
                    i = end_pos + 3
                    in_comment = False
            elif code_fence_len > 0:
                if cur[i] == "`":
                    j = i
                    while j < n and cur[j] == "`":
                        j += 1
                    if j - i == code_fence_len:
                        code_fence_len = 0
                    pieces.append(cur[i:j])
                    i = j
                else:
                    pieces.append(cur[i])
                    i += 1
            else:
                if cur[i] == "\\" and i + 1 < n and cur[i + 1] in ("\\", "`"):
                    pieces.append(cur[i : i + 2])
                    i += 2
                elif cur[i] == "`":
                    j = i
                    while j < n and cur[j] == "`":
                        j += 1
                    code_fence_len = j - i
                    pieces.append(cur[i:j])
                    i = j
                elif cur.startswith("<!--", i):
                    end_pos = cur.find("-->", i + 4)
                    if end_pos == -1:
                        in_comment = True
                        i = n
                    else:
                        i = end_pos + 3
                else:
                    pieces.append(cur[i])
                    i += 1
        out.append((idx, "".join(pieces), False))
    return out


def _split_md_table_row(line: str) -> list[str] | None:
    stripped = line.strip()
    if not stripped or "|" not in stripped:
        return None
    bordered = stripped.startswith("|")
    inner = stripped[1:] if bordered else stripped
    # Strip trailing pipe only when unescaped (preceded by an even number of backslashes).
    if inner.endswith("|"):
        bs = 0
        k = len(inner) - 2
        while k >= 0 and inner[k] == "\\":
            bs += 1
            k -= 1
        if bs % 2 == 0:
            inner = inner[:-1]

    cells: list[str] = []
    buf: list[str] = []
    code_fence_len = 0
    has_pipe = bordered
    i = 0
    n = len(inner)
    while i < n:
        ch = inner[i]
        if code_fence_len == 0:
            if ch == "\\" and i + 1 < n:
                nxt = inner[i + 1]
                if nxt == "\\":
                    buf.append("\\\\")
                    i += 2
                    continue
                if nxt == "|":
                    buf.append("|")
                    i += 2
                    continue
                if nxt == "`":
                    buf.append("`")
                    i += 2
                    continue
            if ch == "`":
                j = i
                while j < n and inner[j] == "`":
                    j += 1
                code_fence_len = j - i
                buf.append(inner[i:j])
                i = j
                continue
            if ch == "|":
                has_pipe = True
                cells.append("".join(buf).strip())
                buf = []
                i += 1
                continue
            buf.append(ch)
            i += 1
        else:
            if ch == "`":
                j = i
                while j < n and inner[j] == "`":
                    j += 1
                run_len = j - i
                if run_len == code_fence_len:
                    code_fence_len = 0
                buf.append(inner[i:j])
                i = j
                continue
            buf.append(ch)
            i += 1

    if not has_pipe:
        return None
    cells.append("".join(buf).strip())
    return cells


def _is_md_table_separator(cells: list[str] | None) -> bool:
    if not cells:
        return False
    return all(bool(TABLE_SEP_CELL_RE.match(c.strip())) for c in cells)


def _iter_md_tables(
    cleaned_lines: list[tuple[int, str, bool]],
) -> list[tuple[int, list[str], list[tuple[int, str, list[str]]], int]]:
    """
    Returns tables as (header_line_no, header_cells, data_rows, end_line_no),
    where each data row is (line_no, cleaned_line, cells).
    """
    tables: list[tuple[int, list[str], list[tuple[int, str, list[str]]], int]] = []
    i = 0
    total = len(cleaned_lines)
    while i < total:
        line_no, text, excluded = cleaned_lines[i]
        if excluded or not text.strip() or text.lstrip().startswith("#"):
            i += 1
            continue
        if i + 1 < total:
            _, next_text, next_excluded = cleaned_lines[i + 1]
            if not next_excluded and next_text.strip():
                header_cells = _split_md_table_row(text)
                sep_cells = _split_md_table_row(next_text)
                if (
                    header_cells is not None
                    and sep_cells is not None
                    and len(header_cells) == len(sep_cells)
                    and _is_md_table_separator(sep_cells)
                ):
                    data_rows: list[tuple[int, str, list[str]]] = []
                    j = i + 2
                    end_line = cleaned_lines[i + 1][0]
                    while j < total:
                        r_no, r_text, r_excl = cleaned_lines[j]
                        if r_excl or not r_text.strip() or r_text.lstrip().startswith("#"):
                            break
                        r_cells = _split_md_table_row(r_text)
                        if r_cells is None:
                            break
                        data_rows.append((r_no, r_text, r_cells))
                        end_line = r_no
                        j += 1
                    tables.append((line_no, header_cells, data_rows, end_line))
                    i = j
                    continue
        i += 1
    return tables


def _extract_leading_status(text: str) -> tuple[str | None, str | None]:
    for line in text.splitlines()[:15]:
        m = STATUS_LINE_RE.match(line)
        if not m:
            continue
        no_links = LINK_RE.sub("", m.group(1))
        stripped_parens = PAREN_NOTE_RE.sub("", no_links)
        badge = BRACKET_BADGE_RE.search(stripped_parens)
        return (badge.group(1) if badge else None, stripped_parens)
    return (None, None)


def _match_placeholder(text: str, placeholders: list[str]) -> str | None:
    for ph in placeholders:
        if ph.isascii() and ph.isalnum():
            if re.search(rf"\b{re.escape(ph)}\b", text, re.IGNORECASE):
                return ph
        elif ph.isascii():
            if re.search(re.escape(ph), text, re.IGNORECASE):
                return ph
        elif ph in text:
            return ph
    return None


def _is_shallow_git_repo(repo_root: Path) -> bool:
    try:
        proc = subprocess.run(
            ["git", "-C", str(repo_root), "rev-parse", "--is-shallow-repository"],
            capture_output=True,
            text=True,
            check=False,
        )
    except OSError:
        return True
    return proc.returncode == 0 and proc.stdout.strip().lower() == "true"


def _batch_verify_git_commits(repo_root: Path, shas: list[str]) -> set[str]:
    if not shas:
        return set()
    payload = "".join(f"{sha}^{{commit}}\n" for sha in shas)
    try:
        proc = subprocess.run(
            ["git", "-C", str(repo_root), "cat-file", "--batch-check"],
            input=payload,
            capture_output=True,
            text=True,
            check=False,
        )
    except OSError:
        return set()
    if proc.returncode != 0:
        return set()
    out_lines = proc.stdout.splitlines()
    if len(out_lines) != len(shas):
        # Fallback to per-SHA verification if batch output was unexpectedly truncated.
        missing_fb: set[str] = set()
        for sha in shas:
            try:
                p = subprocess.run(
                    ["git", "-C", str(repo_root), "cat-file", "-e", f"{sha}^{{commit}}"],
                    capture_output=True,
                    text=True,
                    check=False,
                )
            except OSError:
                return set()
            if p.returncode != 0:
                missing_fb.add(sha)
        return missing_fb
    missing: set[str] = set()
    for sha, out_line in zip(shas, out_lines):
        if out_line.endswith(" missing") or " commit " not in f" {out_line} ":
            missing.add(sha)
    return missing


def check_adr_index_and_superseded_sync(
    repo_root: Path,
    cfg: dict[str, Any],
    errors: list[str],
) -> None:
    if not cfg.get("check_adr_index_sync", True):
        return
    repo_root_resolved = repo_root.resolve()
    adr_dir = repo_root_resolved / "docs/adr"
    readme_path = adr_dir / "README.md"
    if not readme_path.is_file():
        return

    try:
        readme_text = readme_path.read_text(encoding="utf-8")
    except UnicodeDecodeError:
        return

    ignored_dirs = set(cfg["ignored_dir_names"])
    actual_adrs = sorted(
        rel
        for rel in walk_disk_files(adr_dir, repo_root_resolved, ignored_dirs)
        if rel.endswith(".md") and rel != "docs/adr/README.md"
    )

    cleaned = _strip_html_comments_from_lines(readme_text.splitlines())
    indexed_adrs: dict[str, tuple[int, str]] = {}

    for _hdr_no, header_cells, data_rows, _end_no in _iter_md_tables(cleaned):
        status_col_idx: int | None = None
        for col_i, header in enumerate(header_cells):
            if "状态" in header or "status" in header.lower():
                status_col_idx = col_i
                break
        if status_col_idx is None:
            continue

        for row_no, _raw_row, cells in data_rows:
            # Extract the row's primary ADR link ONLY from non-status columns (prefer col 0, then remaining).
            search_order = [c_i for c_i in range(len(cells)) if c_i != status_col_idx]
            matched_rel: str | None = None
            for col_i in search_order:
                cell_clean = INLINE_CODE_RE.sub("", cells[col_i])
                for match in LINK_RE.finditer(cell_clean):
                    raw_full = match.group(1) or match.group(2)
                    if _is_external_or_anchor(raw_full):
                        continue
                    raw_target = raw_full.split("#", 1)[0].split("?", 1)[0]
                    if not raw_target:
                        continue
                    decoded = urllib.parse.unquote(raw_target)
                    if not decoded.endswith(".md"):
                        continue
                    resolved = (readme_path.parent / decoded).resolve()
                    try:
                        rel = resolved.relative_to(repo_root_resolved).as_posix()
                    except ValueError:
                        continue
                    if rel.startswith("docs/adr/") and rel != "docs/adr/README.md":
                        matched_rel = rel
                        break
                if matched_rel is not None:
                    break
            if matched_rel is None:
                continue
            status_cell = cells[status_col_idx] if status_col_idx < len(cells) else ""
            if matched_rel in indexed_adrs:
                errors.append(
                    f"Duplicate ADR entry in `docs/adr/README.md:{row_no}` for `{matched_rel}` "
                    f"(already listed at line {indexed_adrs[matched_rel][0]})."
                )
                continue
            indexed_adrs[matched_rel] = (row_no, status_cell)

    for rel in actual_adrs:
        if rel not in indexed_adrs:
            adr_name = Path(rel).name
            adr_stem = Path(rel).stem
            errors.append(
                f"ADR `{rel}` is missing from `docs/adr/README.md` decision index table. "
                f"Add a row with a relative Markdown link (e.g. `[{adr_stem}]({adr_name})`)."
            )

    for rel, (line_no, status_cell) in sorted(indexed_adrs.items()):
        adr_path = repo_root_resolved / rel
        if not adr_path.is_file():
            continue
        try:
            adr_text = adr_path.read_text(encoding="utf-8")
        except UnicodeDecodeError:
            continue
        file_superseded = is_archive_doc(rel, adr_text, cfg)
        table_superseded = _is_adr_superseded_text(status_cell)
        if file_superseded != table_superseded:
            if file_superseded:
                errors.append(
                    f"`{rel}` is marked Superseded/archived in its header, but `docs/adr/README.md:{line_no}` "
                    f"shows status `{status_cell}`. Update both bidirectionally."
                )
            else:
                errors.append(
                    f"`docs/adr/README.md:{line_no}` marks `{rel}` as `{status_cell}`, but `{rel}` header "
                    "is still active. Update the ADR header status line bidirectionally."
                )


def check_progress_structure_placeholders_and_shas(
    repo_root: Path,
    cfg: dict[str, Any],
    errors: list[str],
) -> None:
    progress_path = repo_root / "docs/PROGRESS.md"
    if not progress_path.is_file():
        return
    try:
        text = progress_path.read_text(encoding="utf-8")
    except UnicodeDecodeError:
        return

    banned_placeholders = [str(p) for p in cfg.get("progress_banned_placeholders", []) if str(p)]
    max_handoff_rows = int(cfg.get("progress_max_handoff_rows", 8))
    verify_shas = bool(cfg.get("progress_verify_handoff_shas", True))

    cleaned = _strip_html_comments_from_lines(text.splitlines())
    tables = _iter_md_tables(cleaned)

    # Map line numbers belonging to markdown tables (header + sep + data rows) and map headings per line.
    table_line_set: set[int] = set()
    for hdr_no, _hdr_cells, data_rows, end_no in tables:
        for ln in range(hdr_no, end_no + 1):
            table_line_set.add(ln)

    heading_is_handoff_by_line: dict[int, bool] = {}
    handoff_heading_level: int | None = None
    sha_refs: list[tuple[int, str]] = []

    for line_no, line_text, excluded in cleaned:
        if excluded:
            continue
        trimmed = line_text.strip()
        if trimmed.startswith("#"):
            level = len(trimmed) - len(trimmed.lstrip("#"))
            heading_body = trimmed.lstrip("#").strip()
            if re.search(r"交接|handoff", heading_body, re.IGNORECASE):
                handoff_heading_level = level
            elif handoff_heading_level is not None and level <= handoff_heading_level:
                handoff_heading_level = None
        heading_is_handoff_by_line[line_no] = handoff_heading_level is not None

        for m in GIT_SHOW_SHA_RE.finditer(line_text):
            sha_refs.append((line_no, m.group(1)))

        if banned_placeholders and line_no not in table_line_set:
            clean_prose = GIT_SHOW_EXAMPLE_CODE_RE.sub("", line_text)
            hit = _match_placeholder(clean_prose, banned_placeholders)
            if hit is not None:
                errors.append(
                    f"`docs/PROGRESS.md:{line_no}` contains unresolved placeholder `{hit}`. "
                    "Commit first to obtain real short SHAs before updating `docs/PROGRESS.md`."
                )

    handoff_row_count = 0
    for hdr_no, header_cells, data_rows, _end_no in tables:
        commit_col_idx: int | None = None
        for col_i, header in enumerate(header_cells):
            if "commit" in header.lower() or "提交" in header:
                commit_col_idx = col_i
                break

        is_handoff_table = bool(heading_is_handoff_by_line.get(hdr_no, False) and commit_col_idx is not None)
        if is_handoff_table:
            handoff_row_count += len(data_rows)

        for row_no, _raw_row, cells in data_rows:
            if banned_placeholders:
                for col_i, cell in enumerate(cells):
                    raw_cell = cell.strip()
                    is_standalone = bool(re.fullmatch(r"[*\s]*(?:(`+)[^`\n]+\1|[^`\n]+)[*\s]*", raw_cell))
                    if col_i == commit_col_idx or is_standalone:
                        candidate = raw_cell.strip("`* ")
                    else:
                        candidate = INLINE_CODE_RE.sub("", raw_cell)
                    hit = _match_placeholder(candidate, banned_placeholders)
                    if hit is not None:
                        errors.append(
                            f"`docs/PROGRESS.md:{row_no}` table cell contains unresolved placeholder `{hit}`. "
                            "Replace placeholders with real commit SHAs or `—`."
                        )
                        break

            if commit_col_idx is not None and commit_col_idx < len(cells):
                commit_cell = LINK_LABEL_RE.sub(r"\1", cells[commit_col_idx])
                for m in HEX_SHA_RE.finditer(commit_cell):
                    tok = m.group(0)
                    if CALENDAR_DATE_8_RE.match(tok):
                        continue
                    sha_refs.append((row_no, tok))

    if max_handoff_rows > 0 and handoff_row_count > max_handoff_rows:
        errors.append(
            f"`docs/PROGRESS.md` handoff log table has {handoff_row_count} rows (max {max_handoff_rows}). "
            f"Roll off oldest entries so only the latest {max_handoff_rows} handoffs remain."
        )

    if verify_shas and sha_refs and (repo_root / ".git").exists() and not _is_shallow_git_repo(repo_root):
        unique_shas = list(dict.fromkeys(sha for _, sha in sha_refs))
        missing_shas = _batch_verify_git_commits(repo_root, unique_shas)
        if missing_shas:
            reported: set[str] = set()
            for line_no, sha in sha_refs:
                if sha in missing_shas and sha not in reported:
                    reported.add(sha)
                    errors.append(
                        f"`docs/PROGRESS.md:{line_no}` references unknown git commit `{sha}`. "
                        f"Verify the commit SHA exists in this repository (`git cat-file -e {sha}^{{commit}}`)."
                    )


def check_tasks_and_specs_lifecycle_and_links(
    repo_root: Path,
    cfg: dict[str, Any],
    errors: list[str],
) -> None:
    check_placement = bool(cfg.get("check_archive_placement", True))
    check_links = bool(cfg.get("check_migratable_relative_links", True))
    if not check_placement and not check_links:
        return
    ignored_dirs = set(cfg["ignored_dir_names"])

    for subdir in ("tasks", "specs"):
        base = repo_root / "docs" / subdir
        for rel in walk_disk_files(base, repo_root, ignored_dirs):
            if not rel.endswith(".md") or rel == "docs/specs/README.md":
                continue
            path = repo_root / rel
            try:
                text = path.read_text(encoding="utf-8")
            except UnicodeDecodeError:
                continue

            badge_text, stripped_status = _extract_leading_status(text)
            cleaned_status = stripped_status.replace("`", "") if stripped_status is not None else None
            if check_placement:
                if subdir == "tasks":
                    is_archived_task = False
                    if badge_text is not None:
                        is_archived_task = bool(
                            SPEC_EXPLICIT_ARCHIVE_RE.search(badge_text) and not SPEC_ACTIVE_RE.search(badge_text)
                        )
                    elif cleaned_status is not None:
                        arch_m = SPEC_EXPLICIT_ARCHIVE_RE.search(cleaned_status)
                        act_m = SPEC_ACTIVE_RE.search(cleaned_status)
                        is_archived_task = bool(arch_m and (act_m is None or arch_m.start() < act_m.start()))
                    if is_archived_task:
                        errors.append(
                            f"Archived task `{rel}` is still inside `docs/tasks/`. "
                            "Run Mode C-1: move it verbatim to `docs/archive/`, update incoming links and `docs/TREE.md`."
                        )
                elif subdir == "specs":
                    is_merged_spec = False
                    if badge_text is not None:
                        is_merged_spec = bool(
                            SPEC_MERGED_RE.search(badge_text) and not SPEC_ACTIVE_RE.search(badge_text)
                        )
                    elif cleaned_status is not None:
                        merged_m = SPEC_MERGED_RE.search(cleaned_status)
                        act_m = SPEC_ACTIVE_RE.search(cleaned_status)
                        is_merged_spec = bool(merged_m and (act_m is None or merged_m.start() < act_m.start()))
                    if is_merged_spec:
                        errors.append(
                            f"Merged delta spec `{rel}` is still inside `docs/specs/`. "
                            "Run Mode C-2: move the merged original to `docs/archive/`, update incoming links and `docs/TREE.md`."
                        )

            is_delta_spec = subdir == "specs" and (
                (badge_text is not None and bool(SPEC_DELTA_RE.search(badge_text)))
                or (badge_text is None and cleaned_status is not None and bool(SPEC_DELTA_RE.search(cleaned_status)))
            )
            is_migratable = subdir == "tasks" or is_delta_spec
            if check_links and is_migratable:
                for idx, line, excluded in _strip_html_comments_from_lines(text.splitlines()):
                    if excluded:
                        continue
                    clean_line = INLINE_CODE_RE.sub("", line)
                    for match in LINK_RE.finditer(clean_line):
                        target = match.group(1) or match.group(2)
                        if _is_external_or_anchor(target):
                            continue
                        path_part = urllib.parse.unquote(target.split("#", 1)[0].split("?", 1)[0])
                        if not path_part:
                            continue
                        norm_part = path_part
                        while norm_part.startswith("./"):
                            norm_part = norm_part[2:]
                        if "/" not in norm_part and norm_part.endswith(".md"):
                            errors.append(
                                f"`{rel}:{idx}` uses bare sibling link `{target}` in a migratable doc; "
                                f"use `../{subdir}/{norm_part}` so moving it to `docs/archive/` keeps outbound links intact."
                            )


def check_ideas_structure(
    repo_root: Path,
    cfg: dict[str, Any],
    errors: list[str],
) -> None:
    allowed_raw = [str(s).strip() for s in cfg.get("ideas_allowed_statuses", []) if str(s).strip()]
    if not allowed_raw:
        return
    ideas_path = repo_root / "docs/IDEAS.md"
    if not ideas_path.is_file():
        return
    try:
        text = ideas_path.read_text(encoding="utf-8")
    except UnicodeDecodeError:
        return

    allowed_lower = {s.lower() for s in allowed_raw}
    seen_ids: dict[str, int] = {}
    cleaned = _strip_html_comments_from_lines(text.splitlines())

    for _hdr_no, header_cells, data_rows, _end_no in _iter_md_tables(cleaned):
        status_col_idx: int | None = None
        for col_i, header in enumerate(header_cells):
            if "状态" in header or "status" in header.lower():
                status_col_idx = col_i
                break
        if status_col_idx is None:
            continue

        for row_no, _raw_row, cells in data_rows:
            if not cells:
                continue
            raw_id = cells[0].strip().strip("`* ")
            if not IDEA_ID_RE.match(raw_id):
                continue
            norm_id = raw_id.upper()
            if norm_id in seen_ids:
                errors.append(
                    f"`docs/IDEAS.md:{row_no}` duplicates idea ID `{raw_id}` (first defined at line {seen_ids[norm_id]})."
                )
            else:
                seen_ids[norm_id] = row_no

            status_cell = cells[status_col_idx] if status_col_idx < len(cells) else ""
            status_val = status_cell.strip().strip("`* ")
            if status_val.lower() not in allowed_lower:
                errors.append(
                    f"`docs/IDEAS.md:{row_no}` has invalid status `{status_val}` for `{raw_id}` "
                    f"(allowed: {', '.join(allowed_raw)})."
                )


def check_tree_archive_status_sync(
    repo_root: Path,
    cfg: dict[str, Any],
    errors: list[str],
) -> None:
    if not cfg.get("check_tree_status_sync", True):
        return
    tree_path = repo_root / "docs/TREE.md"
    if not tree_path.is_file():
        return
    try:
        text = tree_path.read_text(encoding="utf-8")
    except UnicodeDecodeError:
        return

    backtick_re = re.compile(r"`([^`\n]+)`")
    cleaned = _strip_html_comments_from_lines(text.splitlines())

    for _hdr_no, header_cells, data_rows, _end_no in _iter_md_tables(cleaned):
        status_col_idx: int | None = None
        for col_i, header in enumerate(header_cells):
            if "状态" in header or "status" in header.lower():
                status_col_idx = col_i
                break
        if status_col_idx is None:
            continue

        for row_no, _raw_row, cells in data_rows:
            if status_col_idx >= len(cells) or not cells:
                continue
            status_cell = cells[status_col_idx].strip()
            for m_path in backtick_re.finditer(cells[0]):
                rel = m_path.group(1).strip()
                is_adr = rel.startswith("docs/adr/") and rel != "docs/adr/README.md" and rel.endswith(".md")
                is_spec = rel.startswith("docs/specs/") and rel != "docs/specs/README.md" and rel.endswith(".md")
                if not (is_adr or is_spec):
                    continue
                doc_path = repo_root / rel
                if not doc_path.is_file():
                    continue
                try:
                    doc_text = doc_path.read_text(encoding="utf-8")
                except UnicodeDecodeError:
                    continue

                doc_archived = is_archive_doc(rel, doc_text, cfg)
                if is_adr:
                    tree_archived = _is_adr_superseded_text(status_cell)
                else:
                    tree_archived = _is_spec_archived_status(status_cell)
                if doc_archived and not tree_archived:
                    errors.append(
                        f"`docs/TREE.md:{row_no}` lists archived/superseded doc `{rel}` with active status `{status_cell}`. "
                        "Update its `docs/TREE.md` status/section to match its header."
                    )
                elif not doc_archived and tree_archived:
                    errors.append(
                        f"`docs/TREE.md:{row_no}` marks active doc `{rel}` as archived/superseded (`{status_cell}`), "
                        "contradicting its document header."
                    )


def run_all_checks(repo_root: Path, cfg: dict[str, Any]) -> tuple[list[str], list[str]]:
    repo_root = repo_root.resolve()
    tracked = git_index_files(repo_root)
    errors: list[str] = []
    warnings: list[str] = []

    check_harness_symlinks(repo_root, cfg, errors)
    check_layout_and_hygiene(repo_root, cfg, tracked, errors)
    check_tree_bidirectional_sync(repo_root, cfg, errors)
    check_markdown_links_budgets_and_antilog(repo_root, cfg, errors, warnings)
    check_adr_index_and_superseded_sync(repo_root, cfg, errors)
    check_progress_structure_placeholders_and_shas(repo_root, cfg, errors)
    check_tasks_and_specs_lifecycle_and_links(repo_root, cfg, errors)
    check_ideas_structure(repo_root, cfg, errors)
    check_tree_archive_status_sync(repo_root, cfg, errors)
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

    if explicit_repo:
        repo_root = detect_repo_root(explicit_repo, walk_up_git=False)
    else:
        repo_hint: str | None = None
        cwd_hint = payload.get("cwd")
        if isinstance(cwd_hint, str) and cwd_hint:
            repo_hint = cwd_hint
        else:
            ws = payload.get("workspacePaths")
            if isinstance(ws, list) and ws and isinstance(ws[0], str):
                repo_hint = ws[0]
        repo_root = detect_repo_root(repo_hint, walk_up_git=True)

    decision = "continue" if hook_kind == "antigravity-stop" else "block"
    try:
        cfg = load_config(repo_root, explicit_config)
        errors, _warnings = run_all_checks(repo_root, cfg)
    except (FileNotFoundError, ValueError, TypeError, json.JSONDecodeError, re.error) as exc:
        msg = f"Repo contracts guard config/pattern error: {exc}"
        print(json.dumps({"decision": decision, "reason": msg}, ensure_ascii=False))
        return 0
    except Exception as exc:
        print(f"WARN: repo-contracts-guard hook fail-open after unexpected error: {exc}", file=sys.stderr)
        print("{}")
        return 0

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
        errors, warnings = run_all_checks(repo_root, cfg)
    except (FileNotFoundError, ValueError, TypeError, json.JSONDecodeError, re.error) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2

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
