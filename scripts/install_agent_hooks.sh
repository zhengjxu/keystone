#!/usr/bin/env bash
set -euo pipefail

# Optional workspace Agent Runtime Stop-hook installer for repo-contracts-guard.
# Enforces `scripts/check-docs-and-layout.py` even on turns that do NOT run `git commit`,
# preventing cross-session drift and broken-window accumulation across harnesses.
#
# Supported targets:
#   antigravity -> .agents/hooks.json      (Stop hook; decision: "continue")
#   claude      -> .claude/settings.json   (Stop hook; decision: "block")
#   all         -> installs both (default)
#
# Behavior & version-control contract:
#   - Fail-open: returns `{}` (exit 0) if python3 or check-docs-and-layout.py is unavailable,
#     when loop-guard flags (continuationActive / stop_hook_active) are set, or when SKIP_DOC_GUARDS=1.
#   - Version control: commit `.agents/hooks.json` & `.claude/settings.json` (and register in
#     docs/TREE.md) when sharing workspace hooks across a team, or add them to `.gitignore` /
#     `.git/info/exclude` for local-only opt-in.
#
# Usage:
#   ./scripts/install-agent-hooks.sh [--target antigravity|claude|all] [--uninstall]

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TARGET="all"
UNINSTALL=0

while [[ $# -gt 0 ]]; do
    case "$1" in
        --target)
            if [[ $# -lt 2 ]]; then
                echo "ERROR: --target requires one of: antigravity, claude, all" >&2
                exit 2
            fi
            TARGET="$2"
            shift 2
            ;;
        --uninstall)
            UNINSTALL=1
            shift
            ;;
        -h|--help)
            echo "Usage: scripts/install-agent-hooks.sh [--target antigravity|claude|all] [--uninstall]"
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            exit 2
            ;;
    esac
done

case "$TARGET" in
    antigravity|claude|all) ;;
    *)
        echo "ERROR: Invalid --target '$TARGET' (expected: antigravity, claude, all)" >&2
        exit 2
        ;;
esac

if [[ "$UNINSTALL" -eq 0 && ! -f "$ROOT_DIR/scripts/check-docs-and-layout.py" ]]; then
    echo "ERROR: $ROOT_DIR/scripts/check-docs-and-layout.py not found." >&2
    exit 1
fi

python3 - "$ROOT_DIR" "$TARGET" "$UNINSTALL" <<'PY'
import json
import sys
from pathlib import Path

root = Path(sys.argv[1])
target = sys.argv[2]
uninstall = sys.argv[3] == "1"

AGY_HOOK_NAME = "repo-contracts-guard"
AGY_CMD = (
    "sh -c 'command -v python3 >/dev/null 2>&1 || { printf \"{}\\n\"; exit 0; }; "
    "top=$(git rev-parse --show-toplevel 2>/dev/null || true); "
    "for d in \"$top\" . ..; do "
    "if [ -n \"$d\" ] && [ -f \"$d/scripts/check-docs-and-layout.py\" ]; then "
    "exec python3 \"$d/scripts/check-docs-and-layout.py\" --repo \"$d\" --hook antigravity-stop; "
    "fi; done; "
    "printf \"{}\\n\"'"
)
CLAUDE_CMD = (
    "sh -c 'command -v python3 >/dev/null 2>&1 || { printf \"{}\\n\"; exit 0; }; "
    "top=$(git rev-parse --show-toplevel 2>/dev/null || true); "
    "for d in \"${CLAUDE_PROJECT_DIR:-}\" \"$top\" .; do "
    "if [ -n \"$d\" ] && [ -f \"$d/scripts/check-docs-and-layout.py\" ]; then "
    "exec python3 \"$d/scripts/check-docs-and-layout.py\" --repo \"$d\" --hook claude-stop; "
    "fi; done; "
    "printf \"{}\\n\"'"
)


def load_json_dict(path: Path) -> dict:
    if not path.is_file():
        return {}
    raw = path.read_text(encoding="utf-8").strip()
    if not raw:
        return {}
    data = json.loads(raw)
    if not isinstance(data, dict):
        raise ValueError(f"{path} must contain a JSON object")
    return data


def save_json_dict(path: Path, data: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def handle_antigravity() -> None:
    path = root / ".agents" / "hooks.json"
    if uninstall:
        if not path.is_file():
            print(f"==> No Antigravity hook config at {path} (nothing removed).")
            return
        data = load_json_dict(path)
        if AGY_HOOK_NAME not in data:
            print(f"==> No managed '{AGY_HOOK_NAME}' entry in {path} (nothing removed).")
            return
        del data[AGY_HOOK_NAME]
        if data:
            save_json_dict(path, data)
            print(f"==> Removed '{AGY_HOOK_NAME}' from {path}")
        else:
            path.unlink()
            print(f"==> Removed empty {path}")
        return

    data = load_json_dict(path)
    data[AGY_HOOK_NAME] = {
        "Stop": [
            {
                "type": "command",
                "command": AGY_CMD,
                "timeout": 15,
            }
        ]
    }
    save_json_dict(path, data)
    print(f"==> Installed Antigravity Stop hook in {path}")


def _is_managed_claude_hook(item: object) -> bool:
    return isinstance(item, dict) and "--hook claude-stop" in str(item.get("command", ""))


def _strip_managed_claude_hooks(stop_list: list) -> tuple[list, int]:
    cleaned: list = []
    removed = 0
    for entry in stop_list:
        if not isinstance(entry, dict) or not isinstance(entry.get("hooks"), list):
            cleaned.append(entry)
            continue
        orig_hooks = entry["hooks"]
        kept_hooks = [h for h in orig_hooks if not _is_managed_claude_hook(h)]
        diff = len(orig_hooks) - len(kept_hooks)
        removed += diff
        if diff == 0:
            cleaned.append(entry)
        elif kept_hooks:
            updated = dict(entry)
            updated["hooks"] = kept_hooks
            cleaned.append(updated)
    return cleaned, removed


def handle_claude() -> None:
    path = root / ".claude" / "settings.json"
    if uninstall:
        if not path.is_file():
            print(f"==> No Claude Code settings at {path} (nothing removed).")
            return
        data = load_json_dict(path)
        hooks_obj = data.get("hooks")
        if not isinstance(hooks_obj, dict) or not isinstance(hooks_obj.get("Stop"), list):
            print(f"==> No managed Stop hook in {path} (nothing removed).")
            return
        hooks_obj["Stop"], removed = _strip_managed_claude_hooks(hooks_obj["Stop"])
        if removed == 0:
            print(f"==> No managed Stop hook in {path} (nothing removed).")
            return
        if not hooks_obj["Stop"]:
            del hooks_obj["Stop"]
        if not hooks_obj:
            del data["hooks"]
        if data:
            save_json_dict(path, data)
            print(f"==> Removed managed Claude Code Stop hook from {path}")
        else:
            path.unlink()
            print(f"==> Removed empty {path}")
        return

    data = load_json_dict(path)
    hooks_obj = data.setdefault("hooks", {})
    if not isinstance(hooks_obj, dict):
        raise ValueError(f"{path}: 'hooks' must be a JSON object")
    stop_list = hooks_obj.setdefault("Stop", [])
    if not isinstance(stop_list, list):
        raise ValueError(f"{path}: 'hooks.Stop' must be a JSON array")
    stop_list, _ = _strip_managed_claude_hooks(stop_list)
    stop_list.append(
        {
            "hooks": [
                {
                    "type": "command",
                    "command": CLAUDE_CMD,
                    "timeout": 15,
                }
            ]
        }
    )
    hooks_obj["Stop"] = stop_list
    save_json_dict(path, data)
    print(f"==> Installed Claude Code Stop hook in {path}")


if target in ("antigravity", "all"):
    handle_antigravity()
if target in ("claude", "all"):
    handle_claude()
PY
