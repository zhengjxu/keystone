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
    "sh -c 'if [ -f ../scripts/check-docs-and-layout.py ]; then "
    "exec python3 ../scripts/check-docs-and-layout.py --repo .. --hook antigravity-stop; "
    "elif [ -f scripts/check-docs-and-layout.py ]; then "
    "exec python3 scripts/check-docs-and-layout.py --repo . --hook antigravity-stop; "
    "else printf \"{}\\n\"; fi'"
)
CLAUDE_CMD = (
    'sh -c \'root="${CLAUDE_PROJECT_DIR:-.}"; '
    'if [ -f "$root/scripts/check-docs-and-layout.py" ]; then '
    'exec python3 "$root/scripts/check-docs-and-layout.py" --repo "$root" --hook claude-stop; '
    'else printf "{}\\n"; fi\''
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


def _is_managed_claude_entry(entry: object) -> bool:
    if not isinstance(entry, dict):
        return False
    hooks = entry.get("hooks")
    if not isinstance(hooks, list):
        return False
    return any(
        isinstance(h, dict) and "--hook claude-stop" in str(h.get("command", ""))
        for h in hooks
    )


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
        before = len(hooks_obj["Stop"])
        hooks_obj["Stop"] = [e for e in hooks_obj["Stop"] if not _is_managed_claude_entry(e)]
        if len(hooks_obj["Stop"]) == before:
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
    stop_list = [e for e in stop_list if not _is_managed_claude_entry(e)]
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
